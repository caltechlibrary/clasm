package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/caltechlibrary/clasm/internal/awsclient"
	"github.com/caltechlibrary/clasm/internal/config"
	"github.com/caltechlibrary/clasm/internal/inventory"
	"github.com/caltechlibrary/clasm/internal/ui"
	"github.com/caltechlibrary/clasm/internal/workflow"
)

// CLI dispatch modes (PLAN.md Phase 20.64, design brief
// "cli_forms_for_tui_leaves.md"): classifyCLIArgs resolves flag.Args()
// into exactly one of these before any AWS client exists.
const (
	// cliModeNone: no args at all (plain `clasm`) -- today's behavior,
	// unchanged, falls through to the root TUI.
	cliModeNone = ""
	// cliModeDomain: a domain slug with no further args -- deep-links
	// into that domain's own interactive flow (decision 1).
	cliModeDomain = "domain"
	// cliModeLeaf: a domain and leaf slug with no further args --
	// deep-links into that leaf's own interactive flow, one level
	// deeper (decision 1, applied again).
	cliModeLeaf = "leaf"
	// cliModeRun: a domain and leaf slug with trailing args present --
	// always a non-interactive run attempt, whatever the trailing arg
	// count turns out to be. Exact arity is validated later by
	// ParseBackupArchiveArgs/ParseOpenSearchArchiveArgs, once AWS
	// clients exist to resolve the instance argument against -- a wrong
	// count is still a hard usage error (decision 4), just reported one
	// layer down rather than duplicating an arity table here that could
	// drift from the parsers' own.
	cliModeRun = "run"
)

// classifyCLIArgs resolves flag.Args() against the registered domain/
// leaf CLI slugs into one of the four cliMode outcomes, needing no AWS
// client at all -- so an unrecognized domain or leaf, or a domain with
// no CLI sub-commands yet, usage-errors out before any of the setup a
// real dispatch would need (fast, and free of any AWS side effect on a
// mistyped cron line).
func classifyCLIArgs(args []string) (mode, domainSlug, leafSlug string, leafArgs []string, err error) {
	if len(args) == 0 {
		return cliModeNone, "", "", nil, nil
	}

	domainSlug = args[0]
	if !workflow.DomainCLISlugExists(domainSlug) {
		return cliModeNone, "", "", nil, fmt.Errorf("unknown command %q", domainSlug)
	}
	if len(args) == 1 {
		return cliModeDomain, domainSlug, "", nil, nil
	}

	// Every domain has a slug (2026-09-30), so `clasm <domain>` deep-links into
	// any of them, but only RDM Backup & Restore has leaf-level CLI forms yet.
	// A path *under* any other domain is refused here, loudly, rather than
	// silently checking RDM's leaf registry for a domain that isn't RDM.
	if !workflow.DomainHasLeafCLIForms(domainSlug) {
		return cliModeNone, "", "", nil, fmt.Errorf("%q has no CLI sub-commands yet", domainSlug)
	}

	leafSlug = args[1]
	if !workflow.LeafCLISlugExists(domainSlug, leafSlug) {
		return cliModeNone, "", "", nil, fmt.Errorf("unknown command %q under %q", leafSlug, domainSlug)
	}

	leafArgs = args[2:]
	if len(leafArgs) == 0 {
		return cliModeLeaf, domainSlug, leafSlug, nil, nil
	}
	return cliModeRun, domainSlug, leafSlug, leafArgs, nil
}

// refreshForCLIDomain runs domainSlug's loader, the same load the interactive
// path does on entering that domain. A domain with no loader loads nothing up
// front (IAM fetches what it shows), so a script using it never waits on -- or
// fails because of -- another domain's listings.
func refreshForCLIDomain(ctx context.Context, domainSlug string, loaders map[string]func(context.Context) error) error {
	if load, ok := loaders[domainSlug]; ok {
		// An unreachable AWS is DR-0014's exit 69 here too, so a script can
		// tell "try again later" from a command that is wrong.
		return workflow.ClassifyUnavailable(load(ctx))
	}
	return nil
}

// cliEnv is everything a CLI leaf may need, gathered once by main: the AWS
// clients, the listings refresh() has just loaded, and the Postgres rules.
// A leaf takes only the fields it uses, so a test fills in only those.
type cliEnv struct {
	ssmClients      map[string]awsclient.SSMAPI
	ec2Clients      map[string]awsclient.EC2API
	s3Client        awsclient.S3API
	newS3Client     func(ctx context.Context, region string) (awsclient.S3API, error)
	instances       []inventory.Instance
	images          []inventory.Image
	launchTemplates []inventory.LaunchTemplate
	keyPairs        []inventory.KeyPair
	buckets         []inventory.Bucket
	iamClient       awsclient.IAMAPI
	// accountID and region build the ARNs the IAM creating forms need.
	accountID, region string
	// config is the configuration main loaded, for the Configuration forms.
	config    config.Config
	originTag config.OriginTagConfig
	// cloudInitExtractionSGs maps a region to the configured security group for an AMI's
	// temporary instance (cloud_init_extraction_security_groups).
	cloudInitExtractionSGs map[string]string
	rdmPostgresRules       []config.RDMPostgresRule
	saveRDMPostgresRules   func([]config.RDMPostgresRule) error
}

// runCLILeaf resolves leafSlug's positional leafArgs and runs that
// leaf's non-interactive form to completion (PLAN.md Phase 20.64,
// design brief decision 4 -- reached only once classifyCLIArgs has
// already produced cliModeRun for a registered leaf slug). The
// preflight checks the interactive path's own wrapper always runs
// (CheckAWSCLIAvailable, BucketRegion, CheckS3BucketAccess) run here
// too; only the confirmation prompt is skipped, per the design brief's
// "preflight checks always run" rule. Returns the process exit code to
// use: 0 on success, 1 on an AWS/workflow failure, 2 on a usage error
// (bad arguments -- never reached AWS at all).
func runCLILeaf(ctx context.Context, out, eout io.Writer, leafSlug string, leafArgs []string, env cliEnv) int {
	ssmClients, s3Client, newS3Client, instances := env.ssmClients, env.s3Client, env.newS3Client, env.instances
	rdmPostgresRules, saveRDMPostgresRules := env.rdmPostgresRules, env.saveRDMPostgresRules
	switch leafSlug {
	case workflow.ArchiveSQLBackupsCLISlug:
		inst, params, err := workflow.ParseBackupArchiveArgs(leafArgs, instances)
		if err != nil {
			fmt.Fprintf(eout, "%v\n", err)
			return 2
		}
		ssmClient, bucketClient, err := preflightForArchive(ctx, eout, ssmClients, s3Client, newS3Client, inst, params.Bucket)
		if err != nil {
			return 1
		}
		if err := workflow.RunBackupArchiveAndTrimAuto(ctx, out, ssmClient, bucketClient, inst, params); err != nil {
			fmt.Fprintf(eout, "%v\n", err)
			return 1
		}
		return 0

	case workflow.ArchiveOpenSearchSnapshotCLISlug:
		inst, directory, bucket, cleanupDays, cleanupRequested, err := workflow.ParseOpenSearchArchiveArgs(leafArgs, instances)
		if err != nil {
			fmt.Fprintf(eout, "%v\n", err)
			return 2
		}
		ssmClient, bucketClient, err := preflightForArchive(ctx, eout, ssmClients, s3Client, newS3Client, inst, bucket)
		if err != nil {
			return 1
		}
		prefix := workflow.InstanceUploadPrefix(inst)
		indexPrefix := workflow.OpenSearchIndexPrefix(inst)
		if err := workflow.RunArchiveOpenSearchSnapshotAuto(ctx, out, ssmClient, bucketClient, inst, directory, bucket, indexPrefix, prefix, cleanupDays, cleanupRequested); err != nil {
			fmt.Fprintf(eout, "%v\n", err)
			return 1
		}
		return 0

	case workflow.GenerateSQLBackupCLISlug:
		// Mutating but not destructive, and meant for cron: no confirmation, like
		// the archive forms (DR-0177). A usage error never reaches AWS.
		inst, params, err := workflow.ParseSQLBackupArgs(leafArgs, instances)
		if err != nil {
			return reportCLIError(out, eout, err)
		}
		ssmClient, err := workflow.ResolveSSMClient(ssmClients, inst.Region)
		if err != nil {
			fmt.Fprintf(eout, "%v\n", err)
			return 1
		}
		err = workflow.RunSQLBackupAuto(ctx, out, ssmClient, inst, params, rdmPostgresRules, saveRDMPostgresRules)
		return reportCLIError(out, eout, err)

	case workflow.RestoreOpenSearchSnapshotCLISlug:
		// The first destructive form (DR-0177, DR-0180): a dry run unless
		// --confirm names the target or a terminal answers the prompt.
		inst, params, opts, err := workflow.ParseOpenSearchRestoreArgs(leafArgs, instances)
		if err != nil {
			return reportCLIError(out, eout, err)
		}
		if err := (workflow.Gate{Target: inst, Confirms: opts.Confirms}).CheckConfirm(); err != nil {
			return reportCLIError(out, eout, err) // a typo fails before any AWS call
		}
		ssmClient, bucketClient, err := preflightForArchive(ctx, eout, ssmClients, s3Client, newS3Client, inst, params.Bucket)
		if err != nil {
			return 1
		}
		err = workflow.RunRestoreOpenSearchSnapshotAuto(ctx, out, ssmClient, bucketClient, inst, params, opts.Confirms, ui.StdinIsTerminal(), nil, nil)
		return reportCLIError(out, eout, err)

	case workflow.RestoreSQLBackupCLISlug:
		// The second destructive form (DR-0177, DR-0180), on the same gate.
		inst, params, opts, err := workflow.ParseSQLRestoreArgs(leafArgs, instances)
		if err != nil {
			return reportCLIError(out, eout, err)
		}
		// AllowExtras: a --confirm may also name a writable bucket (DR-0187), which
		// only the guard's scan can tell, so only the target is checked here.
		if err := (workflow.Gate{Target: inst, Confirms: opts.Confirms, AllowExtras: true}).CheckConfirm(); err != nil {
			return reportCLIError(out, eout, err) // a typo fails before any AWS call
		}
		ssmClient, bucketClient, err := preflightForArchive(ctx, eout, ssmClients, s3Client, newS3Client, inst, params.Bucket)
		if err != nil {
			return 1
		}
		err = workflow.RunRestoreSQLBackupAuto(ctx, out, ssmClient, bucketClient, inst, workflow.RestoreGuardClients{EC2: env.ec2Clients, IAM: env.iamClient}, rdmPostgresRules, saveRDMPostgresRules, params, opts.Confirms, ui.StdinIsTerminal(), nil, nil)
		return reportCLIError(out, eout, err)

	case workflow.RDMIndexHealthCLISlug:
		// Read-only (DR-0197): no confirmation. A usage error never reaches AWS.
		arg, format, wait, err := workflow.ParseRDMIndexHealthArgs(leafArgs)
		if err != nil {
			return reportCLIError(out, eout, err)
		}
		err = workflow.RunRDMIndexHealthCLI(ctx, out, ssmClients, instances, arg, format, wait, workflow.DefaultSSMPollInterval)
		return reportCLIError(out, eout, err)

	case workflow.RunRecipeCLISlug:
		// Validates the recipe and the arguments before any AWS call (DR-0202); a step that
		// changes the database or indices is gated on the instance's live Environment tag.
		a, err := workflow.ParseRunRecipeArgs(leafArgs)
		if err != nil {
			return reportCLIError(out, eout, err)
		}
		err = workflow.RunRecipeCLI(ctx, out, eout, ssmClients, env.ec2Clients, instances, a, workflow.DefaultSSMPollInterval)
		return reportCLIError(out, eout, err)

	case workflow.InstallIndexTemplatesCLISlug:
		// Additive and undoable, so no confirmation gate (DR-0198, DR-0199). A usage error
		// never reaches AWS.
		arg, format, wait, err := workflow.ParseInstallIndexTemplatesArgs(leafArgs)
		if err != nil {
			return reportCLIError(out, eout, err)
		}
		err = workflow.RunInstallIndexTemplatesCLI(ctx, out, ssmClients, instances, arg, format, wait, workflow.DefaultSSMPollInterval)
		return reportCLIError(out, eout, err)

	case workflow.ConvertLogIndicesCLISlug:
		// Deletes indices, after verified copies: DR-0180's gate on an instance whose live Environment
		// tag is production, none elsewhere (DR-0198). A usage error never reaches AWS.
		arg, format, wait, opts, err := workflow.ParseConvertLogIndicesArgs(leafArgs)
		if err != nil {
			return reportCLIError(out, eout, err)
		}
		err = workflow.RunConvertLogIndicesCLI(ctx, out, eout, ssmClients, env.ec2Clients, instances, arg, opts.Confirms, format, wait, workflow.DefaultSSMPollInterval, ui.StdinIsTerminal(), nil, nil)
		return reportCLIError(out, eout, err)

	default:
		if code, handled := runComputeLeaf(ctx, out, eout, leafSlug, leafArgs, env); handled {
			return code
		}
		if code, handled := runKeyMgmtIAMLeaf(ctx, out, eout, leafSlug, leafArgs, env); handled {
			return code
		}
		if code, handled := runConfigurationLeaf(out, eout, leafSlug, leafArgs, env); handled {
			return code
		}
		if code, handled := runS3TagLeaf(ctx, out, eout, leafSlug, leafArgs, env); handled {
			return code
		}
		// Unreachable: classifyCLIArgs already validated leafSlug
		// against the registered leaf slugs before mode became
		// cliModeRun.
		fmt.Fprintf(eout, "internal error: unhandled CLI leaf %q\n", leafSlug)
		return 2
	}
}

// reportCLIError prints err the way a CLI form's failure is reported and returns
// the exit code for it (workflow.CLIExitCode): a help request prints its usage
// on stdout and exits 0; every other error goes to stderr, exit 2 for a usage
// error and 1 for a failed action. A nil error is 0 and prints nothing -- a dry
// run has already printed its plan.
func reportCLIError(out, eout io.Writer, err error) int {
	var help *workflow.HelpRequested
	switch {
	case err == nil:
		return 0
	case errors.As(err, &help):
		fmt.Fprint(out, help.Usage)
		return 0
	default:
		fmt.Fprintf(eout, "%v\n", err)
		return workflow.CLIExitCode(err)
	}
}

// preflightForArchive runs the archive leaves' shared preflight
// sequence -- resolve the instance's SSM client, CheckAWSCLIAvailable,
// resolve the bucket's own region, build a client scoped to it, and
// CheckS3BucketAccess -- identical to what backupArchiveAndTrim/
// archiveOpenSearchSnapshot's interactive wrappers already do before
// their first prompt. Any failure here is printed and reported via a
// non-nil error; the caller maps that to exit code 1.
func preflightForArchive(ctx context.Context, eout io.Writer, ssmClients map[string]awsclient.SSMAPI, s3Client awsclient.S3API, newS3Client func(ctx context.Context, region string) (awsclient.S3API, error), inst inventory.Instance, bucket string) (awsclient.SSMAPI, awsclient.S3API, error) {
	ssmClient, err := workflow.ResolveSSMClient(ssmClients, inst.Region)
	if err != nil {
		fmt.Fprintf(eout, "%v\n", err)
		return nil, nil, err
	}
	if err := workflow.CheckAWSCLIAvailable(ctx, workflow.NewSSMExecutor(ssmClient, inst.InstanceID), workflow.DefaultBackupListTimeout, workflow.DefaultSSMPollInterval); err != nil {
		fmt.Fprintf(eout, "%v\n", err)
		return nil, nil, err
	}
	bucketRegion, err := workflow.BucketRegion(ctx, s3Client, bucket)
	if err != nil {
		fmt.Fprintf(eout, "%v\n", err)
		return nil, nil, err
	}
	bucketClient, err := newS3Client(ctx, bucketRegion)
	if err != nil {
		fmt.Fprintf(eout, "%v\n", err)
		return nil, nil, err
	}
	if err := workflow.CheckS3BucketAccess(ctx, bucketClient, bucket); err != nil {
		fmt.Fprintf(eout, "%v\n", err)
		return nil, nil, err
	}
	return ssmClient, bucketClient, nil
}
