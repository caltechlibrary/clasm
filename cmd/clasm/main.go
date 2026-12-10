// Command clasm is an interactive CLI for administering AWS EC2 instances,
// AMIs, and S3 backup archives for Caltech Library DLD's infrastructure.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path"
	"syscall"

	"github.com/caltechlibrary/clasm"
	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/config"
	"github.com/caltechlibrary/clasm/internal/debuglog"
	"github.com/caltechlibrary/clasm/internal/inventory"
	appstate "github.com/caltechlibrary/clasm/internal/state"
	"github.com/caltechlibrary/clasm/internal/ui"
	"github.com/caltechlibrary/clasm/internal/workflow"
)

var (
	// Standard Options
	showHelp    bool
	showLicense bool
	showVersion bool
	debugMode   bool
	configPath  string
)

func main() {
	appName := path.Base(os.Args[0])
	version := clasm.Version

	// Standard Options
	flag.BoolVar(&showHelp, "help", false, "display help")
	flag.BoolVar(&showLicense, "license", false, "display license")
	flag.BoolVar(&showVersion, "version", false, "display version")
	flag.BoolVar(&debugMode, "debug", false, "write a JSONL debug log of every AWS SDK call to ./clasm-debug-<timestamp>.jsonl")
	flag.StringVar(&configPath, "config", config.DefaultPath(), "path to clasm' own YAML config file (regions, etc.); AWS credentials are never read from here")

	flag.Parse()

	out := os.Stdout
	eout := os.Stderr

	// -help, -license and -version, and their word forms help, version and license
	// (reserved in every tool we build), answer before anything else is set up.
	if handled, code := infoCommand(appName, clasm.InfoFlags{Help: showHelp, License: showLicense, Version: showVersion}, flag.Args(), out, eout); handled {
		os.Exit(code)
	}

	// Resolve any `<domain-slug> [<leaf-slug> [args...]]` path (PLAN.md
	// Phase 20.64) before anything else -- an unrecognized domain/leaf is
	// a usage error reported and exited on the spot, with no AWS client
	// built and no decorative output printed, same "script/pipe-friendly"
	// treatment as -help/-license/-version above.
	cliMode, cliDomainSlug, cliLeafSlug, cliLeafArgs, cliErr := classifyCLIArgs(flag.Args())
	if cliErr != nil {
		fmt.Fprintf(eout, "%s: %v\n", appName, cliErr)
		os.Exit(2)
	}

	// Clear the terminal before clasm's first line of output, so old
	// scrollback never lingers behind the app (DECISIONS.md, "Clear the
	// screen at startup") -- but only for the actual interactive
	// session, not -help/-license/-version above (which stay script/
	// pipe-friendly) and not a full non-interactive run (cliModeRun),
	// which must never clear the caller's terminal or write anything
	// ahead of its own output -- it's meant to be pasted into a script.
	if cliMode != cliModeRun {
		ui.ClearScreen(out)
	}

	// Ctrl+C (or SIGTERM) between prompts cancels ctx, which every
	// workflow's poll loop already selects on; Ctrl+C *during* an active
	// huh field is instead surfaced as huh.ErrUserAborted (see
	// internal/workflow/menu.go's isExitSignal).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	config.Writer = appName + " " + version
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(eout, "%v\n", err)
		os.Exit(config.ExitCode(err))
	}
	if w := config.PathWarning(configPath); w != "" {
		fmt.Fprintln(eout, w)
	}

	// appState is clasm's own runtime memory (~/.clasm_state, distinct
	// from cfg's hand-edited ~/.clasm) -- currently only Backup Archive
	// & Trim's recalled instance/directory (DECISIONS.md, "Recall Backup
	// Archive & Trim's instance/directory choices per-instance").
	statePath := appstate.DefaultPath()
	appState, err := appstate.Load(statePath)
	if err != nil {
		fmt.Fprintf(eout, "%v\n", err)
		os.Exit(1)
	}
	saveBackupHistory := func(instanceID, directory string) error {
		if appState.BackupArchive.LastDirectoryByInstance == nil {
			appState.BackupArchive.LastDirectoryByInstance = map[string]string{}
		}
		appState.BackupArchive.LastInstanceID = instanceID
		appState.BackupArchive.LastDirectoryByInstance[instanceID] = directory
		return appstate.Save(statePath, appState)
	}
	// saveOpenSearchArchiveHistory is Archive OpenSearch Snapshot to S3's
	// own recalled instance/directory choices (PLAN.md Phase 20.49) --
	// same shape as saveBackupHistory, backed by a separate
	// appState.OpenSearchArchive field so an instance's SQL and
	// OpenSearch backup directory recall never clobber each other (see
	// internal/state/state.go's own doc comment).
	saveOpenSearchArchiveHistory := func(instanceID, directory string) error {
		if appState.OpenSearchArchive.LastDirectoryByInstance == nil {
			appState.OpenSearchArchive.LastDirectoryByInstance = map[string]string{}
		}
		appState.OpenSearchArchive.LastInstanceID = instanceID
		appState.OpenSearchArchive.LastDirectoryByInstance[instanceID] = directory
		return appstate.Save(statePath, appState)
	}

	// -debug wraps every AWS client below in a logging decorator that
	// writes one JSONL record per SDK call (see DESIGN.md, "Debug
	// Logging"); a nil *debuglog.DebugLog makes every Wrap* call below a
	// no-op, so this is the only debug-mode branch in main().
	var dl *debuglog.DebugLog
	if debugMode {
		debugPath := debuglog.DefaultPath()
		var err error
		dl, err = debuglog.New(debugPath)
		if err != nil {
			fmt.Fprintf(eout, "opening debug log: %v\n", err)
			os.Exit(1)
		}
		defer dl.Close()
		fmt.Fprintf(eout, "Debug log: %s\n", debugPath)
	}

	ec2Clients := make(map[string]awsclient.EC2API, len(cfg.Regions))
	ssmClients := make(map[string]awsclient.SSMAPI, len(cfg.Regions))
	for _, region := range cfg.Regions {
		ec2Client, err := awsclient.NewEC2Client(ctx, region)
		if err != nil {
			fmt.Fprintf(eout, "creating EC2 client for %s: %v\n", region, err)
			os.Exit(1)
		}
		// Everything clasm creates in EC2 carries the Origin tag too (DR-0190); read from cfg
		// at each create, like the IAM client's.
		ec2Clients[region] = awsclient.TagEC2Creations(awsclient.WrapEC2(ec2Client, dl, region),
			func() (string, string) { return cfg.OriginTag.Key, cfg.OriginTag.DLDValue })

		ssmClient, err := awsclient.NewSSMClient(ctx, region)
		if err != nil {
			fmt.Fprintf(eout, "creating SSM client for %s: %v\n", region, err)
			os.Exit(1)
		}
		ssmClients[region] = awsclient.WrapSSM(ssmClient, dl, region)
	}

	// A bucket's home region is unrelated to any instance's region, and
	// unknown up front -- Backup Archive & Trim discovers it via
	// workflow.BucketRegion (called on this initial client, which works
	// from any region) and then builds a client actually scoped to that
	// region via newS3Client for every other S3 call (see DECISIONS.md,
	// "Resolve a bucket's actual region before Backup Archive & Trim's
	// access check").
	s3Client, err := awsclient.NewS3Client(ctx, cfg.Regions[0])
	if err != nil {
		fmt.Fprintf(eout, "creating S3 client: %v\n", err)
		os.Exit(1)
	}
	s3Client = awsclient.WrapS3(s3Client, dl, cfg.Regions[0])
	newS3Client := func(ctx context.Context, region string) (awsclient.S3API, error) {
		c, err := awsclient.NewS3Client(ctx, region)
		if err != nil {
			return nil, err
		}
		return awsclient.WrapS3(c, dl, region), nil
	}

	stsClient, err := awsclient.NewSTSClient(ctx, cfg.Regions[0])
	if err != nil {
		fmt.Fprintf(eout, "creating STS client: %v\n", err)
		os.Exit(1)
	}
	stsClient = awsclient.WrapSTS(stsClient, dl, cfg.Regions[0])

	// IAM is a global service, like STS -- one client suffices (Feature 2:
	// "IAM instance profile" pick-or-create).
	iamClient, err := awsclient.NewIAMClient(ctx, cfg.Regions[0])
	if err != nil {
		fmt.Fprintf(eout, "creating IAM client: %v\n", err)
		os.Exit(1)
	}
	iamClient = awsclient.WrapIAM(iamClient, dl, cfg.Regions[0])
	// Everything clasm creates in IAM carries the Origin tag (DR-0189); read from cfg at
	// each create, since Configure can edit it while clasm runs.
	iamClient = awsclient.TagIAMCreations(iamClient, func() (string, string) { return cfg.OriginTag.Key, cfg.OriginTag.DLDValue })
	account, err := awsclient.CheckCredentials(ctx, stsClient)
	if err != nil {
		fmt.Fprintf(eout, "%v\n", err)
		os.Exit(1)
	}

	if cliMode != cliModeRun {
		fmt.Fprintf(out, "clasm %s -- authenticated as AWS account %s\n", version, account)
	}

	colorEnabled := ui.ColorEnabled()
	ui.SetColorEnabled(colorEnabled)

	var state struct {
		instances       []inventory.Instance
		images          []inventory.Image
		launchTemplates []inventory.LaunchTemplate
	}
	// refresh only re-fetches instance/AMI/launch-template data -- it no
	// longer displays it (DESIGN.md, "Terminal UI Architecture: Menus,
	// Actions, Lists, and Managers"). Displaying is showInstances/
	// showAMIs/showLaunchTemplatesList, each reachable only via the
	// Compute menu's own explicit "Show ..." choice (DECISIONS.md,
	// "Split Show resource lists into per-resource-type Compute menu
	// entries" -- same split as refreshS3/showS3ResourceLists below,
	// just three listings instead of one).
	refresh := func(ctx context.Context) error {
		instances, err := inventory.ListInstances(ctx, ec2Clients)
		if err != nil {
			return fmt.Errorf("listing instances: %w", err)
		}
		images, err := inventory.ListImages(ctx, ec2Clients)
		if err != nil {
			return fmt.Errorf("listing AMIs: %w", err)
		}
		launchTemplates, err := inventory.ListLaunchTemplates(ctx, ec2Clients)
		if err != nil {
			return fmt.Errorf("listing launch templates: %w", err)
		}
		state.instances, state.images, state.launchTemplates = instances, images, launchTemplates
		return nil
	}
	showInstances := func(ctx context.Context) error {
		return ui.DisplayInstances(ctx, state.instances)
	}
	showAMIs := func(ctx context.Context) error {
		return ui.DisplayImages(ctx, state.images)
	}
	showLaunchTemplatesList := func(ctx context.Context) error {
		return ui.DisplayLaunchTemplates(ctx, state.launchTemplates)
	}

	var s3State struct {
		buckets []inventory.Bucket
	}
	// refreshS3 only re-fetches bucket data -- it no longer displays it
	// (DESIGN.md, "S3 Resource List Display -- Paged, Accessible-
	// Compatible"). Displaying is showS3ResourceLists, reachable only
	// via the S3 menu's explicit "Show resource lists" choice.
	refreshS3 := func(ctx context.Context) error {
		buckets, err := inventory.ListBuckets(ctx, s3Client, newS3Client)
		if err != nil {
			return fmt.Errorf("listing buckets: %w", err)
		}
		s3State.buckets = buckets
		return nil
	}
	showS3ResourceLists := func(ctx context.Context) error {
		return ui.DisplayBuckets(ctx, s3State.buckets)
	}

	var keyMgmtState struct {
		keyPairs []inventory.KeyPair
	}
	// refreshKeyMgmt only re-fetches key pair (and instance) data -- it no
	// longer displays it. Displaying is showKeyMgmtResourceLists, reachable
	// only via the Key Management menu's explicit "Show resource lists"
	// choice (same split as refresh/showComputeResourceLists above).
	refreshKeyMgmt := func(ctx context.Context) error {
		keyPairs, err := inventory.ListKeyPairs(ctx, ec2Clients)
		if err != nil {
			return fmt.Errorf("listing key pairs: %w", err)
		}
		// Also independently fetch instances (not just key pairs): Delete
		// Key Pair's dependency check needs current instance data
		// regardless of whether the operator has visited Compute yet in
		// this run -- state.instances is only populated once Compute has
		// been entered at least once, and would otherwise silently
		// under-report dependents (see DECISIONS.md, "Key Management
		// independently refreshes instances for Delete Key Pair's
		// dependency check").
		instances, err := inventory.ListInstances(ctx, ec2Clients)
		if err != nil {
			return fmt.Errorf("listing instances: %w", err)
		}
		state.instances = instances
		keyMgmtState.keyPairs = keyPairs
		return nil
	}
	showKeyMgmtResourceLists := func(ctx context.Context) error {
		return ui.DisplayKeyPairs(ctx, keyMgmtState.keyPairs)
	}

	var tagMgmtState struct {
		instances       []inventory.Instance
		images          []inventory.Image
		launchTemplates []inventory.LaunchTemplate
		keyPairs        []inventory.KeyPair
		buckets         []inventory.Bucket
	}
	// refreshTagMgmt independently re-fetches all five resource types
	// the Tag Management domain covers -- not reused from state/
	// keyMgmtState/s3State, since an operator may reach this domain
	// before visiting Compute, Key Management, or S3 in this run (see
	// refreshKeyMgmt's own comment for the same reasoning).
	refreshTagMgmt := func(ctx context.Context) error {
		instances, err := inventory.ListInstances(ctx, ec2Clients)
		if err != nil {
			return fmt.Errorf("listing instances: %w", err)
		}
		images, err := inventory.ListImages(ctx, ec2Clients)
		if err != nil {
			return fmt.Errorf("listing AMIs: %w", err)
		}
		launchTemplates, err := inventory.ListLaunchTemplates(ctx, ec2Clients)
		if err != nil {
			return fmt.Errorf("listing launch templates: %w", err)
		}
		keyPairs, err := inventory.ListKeyPairs(ctx, ec2Clients)
		if err != nil {
			return fmt.Errorf("listing key pairs: %w", err)
		}
		buckets, err := inventory.ListBuckets(ctx, s3Client, newS3Client)
		if err != nil {
			return fmt.Errorf("listing buckets: %w", err)
		}
		tagMgmtState.instances, tagMgmtState.images, tagMgmtState.launchTemplates, tagMgmtState.keyPairs, tagMgmtState.buckets = instances, images, launchTemplates, keyPairs, buckets
		return nil
	}

	actions := workflow.MenuActions{
		CreateInstanceFromAMI: func(ctx context.Context) error {
			return workflow.CreateInstanceFromAMI(ctx, out, ec2Clients, ssmClients, iamClient, state.images)
		},
		CreateInstanceFromCloudInit: func(ctx context.Context) error {
			return workflow.CreateInstanceFromCloudInit(ctx, out, ec2Clients, ssmClients, iamClient, state.images)
		},
		StartEC2Instance: func(ctx context.Context) error {
			return workflow.StartEC2Instance(ctx, out, ec2Clients, state.instances)
		},
		StopEC2Instance: func(ctx context.Context) error {
			return workflow.StopEC2Instance(ctx, out, ec2Clients, state.instances)
		},
		TerminateEC2Instance: func(ctx context.Context) error {
			return workflow.TerminateEC2Instance(ctx, out, ec2Clients, state.instances)
		},
		ResizeInstanceRootVolume: func(ctx context.Context) error {
			return workflow.ResizeInstanceRootVolume(ctx, out, ec2Clients, ssmClients, state.instances)
		},
		AssociateOrReplaceInstanceProfile: func(ctx context.Context) error {
			return workflow.AssociateOrReplaceInstanceProfile(ctx, out, ec2Clients, iamClient, state.instances)
		},
		ManageTags: func(ctx context.Context) error {
			return workflow.ManageTags(ctx, out, ec2Clients, state.instances, state.images)
		},
		CreateAMIFromInstance: func(ctx context.Context) error {
			return workflow.CreateAMIFromInstance(ctx, out, ec2Clients, ssmClients, state.instances)
		},
		RemoveAMI: func(ctx context.Context) error {
			return workflow.RemoveAMI(ctx, out, ec2Clients, state.images, state.instances)
		},
		ShowCloudInit: func(ctx context.Context) error {
			return workflow.ShowCloudInit(ctx, out, ec2Clients, ssmClients, state.instances, state.images, cfg.CloudInitExtractionSecurityGroups)
		},
		ShowLaunchTemplate: func(ctx context.Context) error {
			return workflow.ShowLaunchTemplate(ctx, out, ec2Clients, state.launchTemplates)
		},
		CreateLaunchTemplateFromCloudInit: func(ctx context.Context) error {
			return workflow.CreateLaunchTemplateFromCloudInit(ctx, out, ec2Clients, ssmClients, iamClient, state.images)
		},
		CreateInstanceFromLaunchTemplate: func(ctx context.Context) error {
			return workflow.CreateInstanceFromLaunchTemplate(ctx, out, ec2Clients, state.launchTemplates)
		},
		SyncLaunchTemplate: func(ctx context.Context) error {
			return workflow.SyncLaunchTemplate(ctx, out, ec2Clients, state.launchTemplates)
		},
		ModifyLaunchTemplateSize: func(ctx context.Context) error {
			return workflow.ModifyLaunchTemplateSize(ctx, out, ec2Clients, state.launchTemplates, state.images)
		},
		PromoteLaunchTemplateVersion: func(ctx context.Context) error {
			return workflow.PromoteLaunchTemplateVersion(ctx, out, ec2Clients, state.launchTemplates)
		},
		DeleteLaunchTemplateVersions: func(ctx context.Context) error {
			return workflow.DeleteLaunchTemplateVersions(ctx, out, ec2Clients, state.launchTemplates)
		},
		DeleteLaunchTemplate: func(ctx context.Context) error {
			return workflow.DeleteLaunchTemplate(ctx, out, ec2Clients, state.launchTemplates)
		},
		Refresh:             refresh,
		ShowInstances:       showInstances,
		ShowAMIs:            showAMIs,
		ShowLaunchTemplates: showLaunchTemplatesList,
		ShowInstanceDetail: func(ctx context.Context) error {
			return workflow.ShowInstanceDetail(ctx, out, ec2Clients, state.instances)
		},
		ShowAMIDetail: func(ctx context.Context) error {
			return workflow.ShowAMIDetail(ctx, out, ec2Clients, state.images)
		},
	}

	s3Actions := workflow.S3Actions{
		CreateBucket: func(ctx context.Context) error {
			return workflow.CreateBucket(ctx, out, newS3Client, cfg.Regions, cfg.OriginTag, account)
		},
		ConfigureWebsite: func(ctx context.Context) error {
			return workflow.ConfigureBucketWebsite(ctx, out, newS3Client, s3State.buckets)
		},
		RestrictWebsiteAccess: func(ctx context.Context) error {
			return workflow.ManageBucketAccess(ctx, out, newS3Client, s3State.buckets)
		},
		BrowseAndManageObjects: func(ctx context.Context) error {
			return workflow.BrowseAndManageObjects(ctx, out, newS3Client, s3State.buckets)
		},
		ManageLifecyclePolicies: func(ctx context.Context) error {
			return workflow.ManageBucketLifecyclePolicies(ctx, out, newS3Client, s3State.buckets)
		},
		DeleteBucket: func(ctx context.Context) error {
			return workflow.DeleteBucket(ctx, out, newS3Client, s3State.buckets)
		},
		Refresh:           refreshS3,
		ShowResourceLists: showS3ResourceLists,
	}

	keyMgmtActions := workflow.KeyMgmtActions{
		CreateKeyPair: func(ctx context.Context) error {
			return workflow.CreateKeyPairStandalone(ctx, out, ec2Clients)
		},
		ImportKeyPair: func(ctx context.Context) error {
			return workflow.ImportKeyPairStandalone(ctx, out, ec2Clients)
		},
		DeleteKeyPair: func(ctx context.Context) error {
			return workflow.DeleteKeyPair(ctx, out, ec2Clients, keyMgmtState.keyPairs, state.instances)
		},
		Refresh:           refreshKeyMgmt,
		ShowResourceLists: showKeyMgmtResourceLists,
	}

	tagMgmtActions := workflow.TagMgmtActions{
		ManageTags: func(ctx context.Context) error {
			return workflow.ManageResourceTags(ctx, out, ec2Clients, newS3Client, iamClient, cfg.OriginTag, tagMgmtState.instances, tagMgmtState.images, tagMgmtState.launchTemplates, tagMgmtState.keyPairs, tagMgmtState.buckets)
		},
		ShowAllTags: func(ctx context.Context) error {
			return workflow.ShowAllTags(ctx, out, ec2Clients, newS3Client, iamClient, cfg.OriginTag, tagMgmtState.instances, tagMgmtState.images, tagMgmtState.launchTemplates, tagMgmtState.keyPairs, tagMgmtState.buckets)
		},
		ShowUntagged: func(ctx context.Context) error {
			return workflow.ShowUntagged(ctx, out, workflow.TagSources{
				EC2Clients: ec2Clients, NewS3Client: newS3Client, IAMClient: iamClient, OriginTag: cfg.OriginTag,
				Instances: tagMgmtState.instances, Images: tagMgmtState.images, LaunchTemplates: tagMgmtState.launchTemplates,
				KeyPairs: tagMgmtState.keyPairs, Buckets: tagMgmtState.buckets,
			})
		},
		Refresh: refreshTagMgmt,
	}

	iamActions := workflow.IAMActions{
		ShowRoles: func(ctx context.Context) error {
			return workflow.ShowIAMRoles(ctx, iamClient, cfg.OriginTag)
		},
		ShowInstanceProfiles: func(ctx context.Context) error {
			return workflow.ShowIAMInstanceProfiles(ctx, iamClient, cfg.OriginTag)
		},
		ShowPolicies: func(ctx context.Context) error {
			return workflow.ShowIAMPolicies(ctx, iamClient, cfg.OriginTag)
		},
		ViewRoleDetail: func(ctx context.Context) error {
			return workflow.ViewIAMRoleDetail(ctx, out, iamClient, cfg.OriginTag)
		},
		ViewInstanceProfileDetail: func(ctx context.Context) error {
			return workflow.ViewIAMInstanceProfileDetail(ctx, out, iamClient, cfg.OriginTag)
		},
		CreateInstanceProfile: func(ctx context.Context) error {
			return workflow.CreateInstanceProfile(ctx, out, iamClient, cfg.OriginTag)
		},
		CreateRoleFromTemplate: func(ctx context.Context) error {
			return workflow.CreateIAMRoleFromTemplate(ctx, out, iamClient, cfg.OriginTag, account, cfg.Regions[0])
		},
		DeleteRole: func(ctx context.Context) error {
			return workflow.DeleteIAMRole(ctx, out, iamClient, cfg.OriginTag)
		},
		AttachPolicyToRole: func(ctx context.Context) error {
			return workflow.AttachPolicyToRole(ctx, out, iamClient, cfg.OriginTag)
		},
		DetachPolicyFromRole: func(ctx context.Context) error {
			return workflow.DetachPolicyFromRole(ctx, out, iamClient, cfg.OriginTag)
		},
		RemoveRoleFromInstanceProfile: func(ctx context.Context) error {
			return workflow.RemoveRoleFromInstanceProfile(ctx, out, iamClient, cfg.OriginTag)
		},
		DeleteInstanceProfile: func(ctx context.Context) error {
			return workflow.DeleteInstanceProfile(ctx, out, iamClient, cfg.OriginTag)
		},
	}

	// backupHistory is shared by RunSQLBackup and ArchiveSQL below -- both
	// recall/persist the same instance/directory choices (DESIGN.md, "Run
	// SQL Backup": "picking here pre-positions Archive SQL's own
	// instance/directory defaults too, since both write through the same
	// hist.Save callback").
	backupHistory := workflow.BackupHistory{
		LastInstanceID:          appState.BackupArchive.LastInstanceID,
		LastDirectoryByInstance: appState.BackupArchive.LastDirectoryByInstance,
		Save:                    saveBackupHistory,
	}
	// openSearchArchiveHistory is Archive OpenSearch Snapshot to S3's own
	// BackupHistory instantiation (PLAN.md Phase 20.49) -- same type as
	// backupHistory above, but backed by appState.OpenSearchArchive, not
	// appState.BackupArchive.
	openSearchArchiveHistory := workflow.BackupHistory{
		LastInstanceID:          appState.OpenSearchArchive.LastInstanceID,
		LastDirectoryByInstance: appState.OpenSearchArchive.LastDirectoryByInstance,
		Save:                    saveOpenSearchArchiveHistory,
	}
	// saveRDMPostgresRules persists rdm_postgres_config to ~/.clasm
	// immediately -- best-effort, warn-on-failure, matching
	// saveBackupHistory's own "convenience lost, not fatal" spirit
	// (DECISIONS.md, "RDM Postgres container/DB naming..."). Updates the
	// same cfg used elsewhere in main (BackupDirectories, Regions, ...),
	// independent of the Configure clasm domain's own separately-loaded,
	// explicit-Save working copy.
	saveRDMPostgresRules := func(rules []config.RDMPostgresRule) error {
		cfg.RDMPostgresConfig = rules
		return config.Save(configPath, cfg)
	}
	// archiveSQLAction is Feature 11, relocated here unchanged from
	// Compute (DESIGN.md, "RDM Backup & Restore Domain"; PLAN.md Phase
	// 20.48) -- the closure body itself is untouched, only which struct
	// field it's assigned to changed. Named so RunSQLBackup can invoke it
	// directly on confirm (DESIGN.md, "Run SQL Backup"), without a
	// struct-self-reference.
	// archiveSQLAction prints the non-interactive equivalent of a
	// successful run right after it, via the report callback (PLAN.md
	// Phase 20.64 item 5) -- report fires once the params this run uses
	// are resolved, whatever happens afterward, so haveReport alone (not
	// err == nil) is the right guard: a "No files ... nothing to do."
	// early return is still success worth reproducing later.
	archiveSQLAction := func(ctx context.Context) error {
		var reported workflow.BackupArchiveParams
		var haveReport bool
		err := workflow.BackupArchiveAndTrim(ctx, out, ssmClients, s3Client, newS3Client, state.instances, cfg.BackupDirectories, backupHistory,
			func(p workflow.BackupArchiveParams) { reported, haveReport = p, true })
		if err == nil && haveReport {
			fmt.Fprintf(out, "\nReproduce this run non-interactively:\n  %s\n", pastableArchiveSQLCommand(appName, reported))
		}
		return err
	}

	rdmActions := workflow.RDMBackupRestoreActions{
		RunSQLBackup: func(ctx context.Context) error {
			var reported workflow.SQLBackupParams
			var haveReport bool
			err := workflow.RunSQLBackup(ctx, out, ssmClients, state.instances, cfg.BackupDirectories, cfg.RDMPostgresConfig, backupHistory, saveRDMPostgresRules,
				func(p workflow.SQLBackupParams) { reported, haveReport = p, true })
			if err == nil && haveReport {
				fmt.Fprintf(out, "\nReproduce this run non-interactively:\n  %s\n", pastableGenerateSQLBackupCommand(appName, reported))
			}
			return err
		},
		ArchiveSQL: archiveSQLAction,
		// ArchiveOpenSearch (Phase 20.49), RestoreSQL (Phase 20.50), and
		// RestoreOpenSearch (Phase 20.51) all now implemented -- no
		// remaining stubs in this domain.
		ArchiveOpenSearch: func(ctx context.Context) error {
			var reported workflow.ArchiveOpenSearchParams
			var haveReport bool
			err := workflow.ArchiveOpenSearchSnapshot(ctx, out, ssmClients, s3Client, newS3Client, state.instances, cfg.OpenSearchBackupDirectories, openSearchArchiveHistory,
				func(p workflow.ArchiveOpenSearchParams) { reported, haveReport = p, true })
			if err == nil && haveReport {
				fmt.Fprintf(out, "\nReproduce this run non-interactively:\n  %s\n", pastableArchiveOpenSearchCommand(appName, reported))
			}
			return err
		},
		RestoreSQL: func(ctx context.Context) error {
			return workflow.RestoreSQLBackup(ctx, out, ssmClients, s3Client, newS3Client, workflow.RestoreGuardClients{EC2: ec2Clients, IAM: iamClient}, state.instances, cfg.RDMPostgresConfig, saveRDMPostgresRules)
		},
		RestoreOpenSearch: func(ctx context.Context) error {
			return workflow.RestoreOpenSearchSnapshot(ctx, out, ssmClients, s3Client, newS3Client, state.instances, cfg.OpenSearchBackupDirectories)
		},
		CheckIndexHealth: func(ctx context.Context) error {
			return workflow.RDMIndexHealth(ctx, out, ssmClients, state.instances)
		},
		InstallTemplates: func(ctx context.Context) error {
			return workflow.InstallIndexTemplates(ctx, out, ssmClients, state.instances)
		},
		ConvertLogIndices: func(ctx context.Context) error {
			return workflow.ConvertLogIndicesMenu(ctx, out, ssmClients, ec2Clients, state.instances)
		},
		Refresh: refresh,
	}

	domains := workflow.DomainActions{
		Compute: func(ctx context.Context) error {
			// Fetch and display the Compute listing on every entry into
			// this domain (DESIGN.md, "Navigation: Domain Picker") --
			// not once at startup, since the operator may return here
			// after working in another domain.
			if err := refresh(ctx); err != nil {
				return err
			}
			return workflow.RunMainMenu(ctx, out, actions)
		},
		KeyManagement: func(ctx context.Context) error {
			if err := refreshKeyMgmt(ctx); err != nil {
				return err
			}
			return workflow.RunKeyMgmtMenu(ctx, out, keyMgmtActions)
		},
		S3: func(ctx context.Context) error {
			// Fetch (not display -- see refreshS3's own comment) the S3
			// listing on every entry into this domain, so it's current by
			// the time the operator might choose "Show resource lists."
			// Unlike Compute/Key Management, the S3 menu itself no longer
			// shows a resource list on entry (DESIGN.md, "S3 Resource List
			// Display -- Paged, Accessible-Compatible").
			if err := refreshS3(ctx); err != nil {
				return err
			}
			return workflow.RunS3Menu(ctx, out, s3Actions)
		},
		TagManagement: func(ctx context.Context) error {
			if err := refreshTagMgmt(ctx); err != nil {
				return err
			}
			return workflow.RunTagMgmtMenu(ctx, out, tagMgmtActions)
		},
		IAM: func(ctx context.Context) error {
			return workflow.RunIAMMenu(ctx, out, iamActions)
		},
		Configuration: func(ctx context.Context) error {
			menuErr := workflow.RunConfigureMenu(ctx, out, configPath, ec2Clients)
			// RunConfigureMenu loads its own separate, independent copy of
			// configPath (config.Load, keyed only by the path -- see its
			// own doc comment), edits it, and Save writes that copy to
			// disk -- but every other domain's closures in this same
			// running process (RunSQLBackup/RestoreSQL/ArchiveSQL/
			// ArchiveOpenSearch/the IAM domain's OriginTag) read live off
			// this outer cfg variable, which was otherwise never reloaded
			// after startup. Without this, a Save made inside Configure
			// clasm silently had no effect until the whole process was
			// restarted -- a real bug found live 2026-08-18 restoring
			// against caltechdata-restore-test (DECISIONS.md, "Configure
			// clasm edits didn't take effect until restart -- reload cfg
			// after returning from the Configure clasm domain"). Reassigns
			// the same outer `cfg` (not a new `:=` shadow), so every
			// closure that reads `cfg.XXX` at call time -- all of them do,
			// none pre-extract a value at closure-creation time -- picks
			// up the change immediately. Regions are the one deliberate
			// exception: ssmClients/ec2Clients/etc. were already built
			// from the old region list at startup and aren't recreated
			// here, matching Configure clasm's own existing "Region
			// changes take effect the next time clasm is launched" notice.
			if reloaded, reloadErr := config.Load(configPath); reloadErr != nil {
				fmt.Fprintf(out, "warning: could not reload config after Configure clasm: %v\n", reloadErr)
			} else {
				cfg = reloaded
			}
			return menuErr
		},
		RDMBackupRestore: func(ctx context.Context) error {
			// Fetch (not display) the instance listing on every entry
			// into this domain, same rationale as Compute/S3 -- ArchiveSQL/
			// RestoreSQL/RestoreOpenSearch all pick from state.instances.
			if err := refresh(ctx); err != nil {
				return err
			}
			return workflow.RunRDMBackupRestoreMenu(ctx, out, rdmActions)
		},
		RDMMigration: func(ctx context.Context) error {
			return workflow.RunRDMMigrationMenu(ctx, out)
		},
	}

	// The loader each CLI domain runs first -- the same one its interactive
	// closure runs on entry. IAM has none.
	cliLoaders := map[string]func(context.Context) error{
		workflow.ComputeDomainCLISlug:          refresh,
		workflow.RDMBackupRestoreDomainCLISlug: refresh,
		workflow.RDMMigrationDomainCLISlug:     refresh,
		workflow.KeyManagementDomainCLISlug:    refreshKeyMgmt,
		workflow.S3DomainCLISlug:               refreshS3,
		workflow.TagManagementDomainCLISlug:    refreshTagMgmt,
	}

	switch cliMode {
	case cliModeNone:
		if err := workflow.RunDomainPicker(ctx, out, domains); err != nil {
			fmt.Fprintf(eout, "%v\n", err)
			os.Exit(1)
		}
	case cliModeDomain:
		if _, err := workflow.RunDomainPickerFromSlug(ctx, out, domains, cliDomainSlug); err != nil {
			fmt.Fprintf(eout, "%v\n", err)
			os.Exit(1)
		}
	case cliModeLeaf:
		// Same data each domain's own closure loads on entry (DESIGN.md,
		// "Navigation: Domain Picker") -- the deep-linked leaf reads the same
		// state. IAM fetches what it shows and loads nothing up front.
		if err := refreshForCLIDomain(ctx, cliDomainSlug, cliLoaders); err != nil {
			fmt.Fprintf(eout, "%v\n", err)
			os.Exit(workflow.CLIExitCode(err))
		}
		var leafErr error
		switch cliDomainSlug {
		case workflow.ComputeDomainCLISlug:
			_, leafErr = workflow.RunMainMenuFromSlug(ctx, out, actions, cliLeafSlug)
		case workflow.KeyManagementDomainCLISlug:
			_, leafErr = workflow.RunKeyMgmtMenuFromSlug(ctx, out, keyMgmtActions, cliLeafSlug)
		case workflow.IAMDomainCLISlug:
			_, leafErr = workflow.RunIAMMenuFromSlug(ctx, out, iamActions, cliLeafSlug)
		case workflow.S3DomainCLISlug:
			_, leafErr = workflow.RunS3MenuFromSlug(ctx, out, s3Actions, cliLeafSlug)
		case workflow.TagManagementDomainCLISlug:
			_, leafErr = workflow.RunTagMgmtMenuFromSlug(ctx, out, tagMgmtActions, cliLeafSlug)
		case workflow.ConfigurationDomainCLISlug:
			_, leafErr = workflow.RunConfigureMenuFromSlug(ctx, out, configPath, ec2Clients, cliLeafSlug)
		case workflow.RDMMigrationDomainCLISlug:
			if err := workflow.RunRDMMigrationMenu(ctx, out); err != nil && !errors.Is(err, workflow.ErrBackToDomainPicker) {
				leafErr = err
			}
		default:
			_, leafErr = workflow.RunRDMBackupRestoreMenuFromSlug(ctx, out, rdmActions, cliLeafSlug)
		}
		if leafErr != nil {
			fmt.Fprintf(eout, "%v\n", leafErr)
			os.Exit(1)
		}
	case cliModeRun:
		if err := refreshForCLIDomain(ctx, cliDomainSlug, cliLoaders); err != nil {
			fmt.Fprintf(eout, "%v\n", err)
			os.Exit(workflow.CLIExitCode(err))
		}
		env := cliEnv{
			ssmClients: ssmClients, ec2Clients: ec2Clients, s3Client: s3Client, newS3Client: newS3Client,
			instances: state.instances, images: state.images, launchTemplates: state.launchTemplates,
			keyPairs: keyMgmtState.keyPairs, buckets: s3State.buckets, iamClient: iamClient, originTag: cfg.OriginTag, accountID: account, region: cfg.Regions[0],
			rdmPostgresRules: cfg.RDMPostgresConfig, saveRDMPostgresRules: saveRDMPostgresRules,
			cloudInitExtractionSGs: cfg.CloudInitExtractionSecurityGroups, config: cfg,
		}
		if cliDomainSlug == workflow.TagManagementDomainCLISlug {
			// Tag Management loads its own five lists independently of Compute,
			// Key Management and S3 (refreshTagMgmt); its leaves read those.
			env.instances, env.images, env.launchTemplates = tagMgmtState.instances, tagMgmtState.images, tagMgmtState.launchTemplates
			env.keyPairs, env.buckets = tagMgmtState.keyPairs, tagMgmtState.buckets
		}
		os.Exit(runCLILeaf(ctx, out, eout, cliLeafSlug, cliLeafArgs, env))
	}
}
