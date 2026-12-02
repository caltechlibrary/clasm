// Command clmpm manages Multipass instances for rehearsing Invenio RDM
// upgrades and loading production data: the Multipass counterpart of clasm
// (DR-0201). It never imports the AWS workflow code.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/caltechlibrary/clasm"
	"github.com/caltechlibrary/clasm/internal/config"
	"github.com/caltechlibrary/clasm/internal/executor"
	"github.com/caltechlibrary/clasm/internal/mpreflight"
	"github.com/caltechlibrary/clasm/internal/multipass"
	"github.com/caltechlibrary/clasm/internal/rdmfetch"
)

// Exit codes (workspace DR-0014). clmpm uses this subset.
const (
	exitOK          = 0
	exitNegative    = 1  // the answer is no: no such instance, or the state forbids it
	exitUsage       = 2  // the command line is wrong
	exitData        = 65 // content read is wrong: a download failed verification
	exitNoInput     = 66 // a named input file is missing
	exitUnavailable = 69 // multipass cannot be run
	exitConfig      = 78 // a configuration file is present but wrong
	exitInternal    = 70 // a bug, or an error nothing classified
	exitTempFail    = 75 // retrying later may succeed (a wait timed out)
)

// deps is what the command needs from outside, so a test can supply a fake
// multipass and a fake host.
type deps struct {
	ctx         context.Context
	client      *multipass.Client
	newExecutor func(vm string) executor.Executor
	backups     backupDeps

	// recipeRemoteDir is where run-recipe keeps its files on the host; "" for the default. Tests set it.
	recipeRemoteDir string
}

type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

// classify maps an error to its DR-0014 exit code and class name.
func classify(err error) (int, string) {
	var u *usageError
	var unavail *unavailableError
	var refused *mpreflight.RefusedError
	var negative *negativeError
	switch {
	case errors.As(err, &u):
		return exitUsage, "usage"
	case recipeClassified(err):
		return recipeCode(err)
	case errors.Is(err, fs.ErrNotExist):
		return exitNoInput, "no_input"
	case errors.Is(err, config.ErrNewerConfig), errors.Is(err, config.ErrInvalidConfig):
		return exitConfig, "config"
	case errors.Is(err, multipass.ErrUnavailable):
		return exitUnavailable, "unavailable"
	case errors.Is(err, multipass.ErrWaitTimeout):
		return exitTempFail, "temp_fail"
	case errors.Is(err, rdmfetch.ErrCorrupt):
		return exitData, "data"
	case errors.As(err, &unavail):
		return exitUnavailable, "unavailable"
	case errors.As(err, &refused), errors.As(err, &negative), errors.Is(err, rdmfetch.ErrNotFound):
		return exitNegative, "negative"
	case errors.Is(err, multipass.ErrNotFound), errors.Is(err, multipass.ErrFailed),
		errors.Is(err, multipass.ErrCloudInit), errors.Is(err, context.Canceled):
		return exitNegative, "negative"
	}
	return exitInternal, "internal"
}

const verbList = `  list-instances                    show every instance
  show-instance-detail NAME         show one instance's state and resources
  launch-instance-from-cloud-init NAME CLOUD-INIT-FILE
                                    create an instance (-cpus -memory -disk -image)
  start-instance NAME               start a stopped instance
  stop-instance NAME                stop a running instance
  delete-instance NAME              dry run; -confirm deletes, -purge removes for good
  clone-instance SOURCE NAME        copy a stopped instance
  snapshot-instance NAME SNAPSHOT   snapshot a stopped instance (-comment)
  restore-snapshot NAME SNAPSHOT    dry run; -confirm discards current state and restores
  wait-for-cloud-init NAME          wait until cloud-init finishes (-wait -poll)

  list-backups SOURCE               list the SQL dumps and OpenSearch snapshots in S3 (read-only)
  fetch-backups SOURCE              download and verify the newest of each (-dump -snapshot)
  run-preflights VM                 mail, credentials, DataCite, disk, services stopped
                                    (-set-mail-suppression -set-datacite-safeguards)
  stop-application VM               dry run; -confirm stops the RDM services
  start-application VM              dry run; -confirm starts them
  restore-sql VM SOURCE             dry run; -confirm fetches, checks and loads a dump
  restore-opensearch VM SOURCE      dry run; -confirm fetches, checks and loads a snapshot
                                    (both: -snapshot-first takes a safety snapshot)
  check-index-health VM             the RDM log indices after a load
  show-user-data VM                 where the production data now is
  remove-fetched-backups            dry run; -confirm deletes the downloads on this machine

  run-recipe VM DIR [NAME=value]... run an upgrade recipe (DR-0202): dry run until -apply;
                                    -confirm permits database and index steps; -from resumes`

const helpText = `%{app_name}(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

{app_name} -- manage Multipass virtual machines for Invenio RDM rehearsals

# SYNOPSIS

{app_name} VERB [-text|-json] \[OPTIONS\] [ARGUMENTS]

{app_name} help [TOPIC] | version | license

{app_name} -help [TOPIC] | -version | -license

# DESCRIPTION

{app_name} is the Multipass companion of clasm. It creates, snapshots and clones
local virtual machines, loads a production SQL dump and OpenSearch snapshot from
S3 into one, runs the pre-flight checks that keep production credentials, mail
and DataCite registration away from it, and runs an upgrade recipe on it. It
shares the configuration file ~/.clasm with clasm. It is experimental until 1.0,
like clasm's command line forms: verb names and output may change.

Two rules apply to every verb.

1. Options go before the arguments. The program stops reading options at the
   first argument, so an option written after an argument is not an option. It
   is a usage error (exit 2) and nothing runs. This does not work:

        clmpm restore-sql my-vm caltechauthors-v13 -confirm

   Write it this way:

        clmpm restore-sql -confirm my-vm caltechauthors-v13

2. A verb that changes or discards state is a dry run until it is given
   -confirm: it says what it would do and changes nothing. run-recipe also
   needs -apply to run its steps (see its entry).

The output is plain text, or JSON with -json. With -json an error is a JSON object
on standard error. Launching defaults to Ubuntu 24.04, which the RDM cloud-init
files target.

In the verb entries, NAME and VM are the name of a Multipass instance, and SOURCE
is the name under which the SQL dumps and OpenSearch snapshots are filed in the
S3 buckets, such as caltechauthors-v13.

# VERBS

## Instances

list-instances
: Show every instance with its state, IPv4 addresses and release.

show-instance-detail NAME
: Show one instance's state, release, CPUs, memory and disk (used of total) and
  how many snapshots it has.

launch-instance-from-cloud-init [-cpus N] [-memory SIZE] [-disk SIZE] [-image NAME] NAME CLOUD-INIT-FILE
: Create an instance from a cloud-init file. It returns when Multipass has
  launched the instance, not when cloud-init has finished: follow it with
  wait-for-cloud-init. Without -cpus, -memory and -disk Multipass gives the
  instance far too little for the RDM cloud-init files; see SIZING A VIRTUAL
  MACHINE.

wait-for-cloud-init [-wait DURATION] [-poll DURATION] NAME
: Wait until cloud-init has finished and report its status. It gives up after
  -wait (default 20m, exit 75), checking every -poll (default 10s).

start-instance NAME
: Start a stopped instance.

stop-instance NAME
: Stop a running instance.

clone-instance SOURCE NAME
: Copy a stopped instance to a new one.

snapshot-instance [-comment TEXT] NAME SNAPSHOT
: Take a snapshot of a stopped instance.

restore-snapshot [-confirm] NAME SNAPSHOT
: Dry run. With -confirm, discard the instance's current state and restore the
  snapshot.

delete-instance [-confirm] [-purge] NAME
: Dry run. With -confirm, delete the instance; with -purge as well, remove it
  for good.

## Backups and restores

list-backups [-n N] SOURCE
: List the SQL dumps in the SQL bucket and the OpenSearch snapshots in the
  OpenSearch bucket, newest first. Read-only. -n is how many dumps to list
  (default 10).

fetch-backups [-dump KEY] [-snapshot NAME] [-skip-sql] [-skip-opensearch] SOURCE
: Download the newest SQL dump and the newest OpenSearch snapshot, or the ones
  named with -dump and -snapshot, into the cache directory (-cache, default
  ~/.cache/clasm/fetch) and verify them. A download that fails verification is
  exit 65. The downloads hold production data: see remove-fetched-backups.

run-preflights [-set-mail-suppression] [-set-datacite-safeguards] [-require-stopped] [-need BYTES] VM
: Run the checks in PRE-FLIGHT CHECKS and report each one. Exit 1 if any fails.
  With -set-mail-suppression or -set-datacite-safeguards the matching check is
  fixed first and then read again.

stop-application [-confirm] VM
: Dry run. With -confirm, stop the RDM services on the VM.

start-application [-confirm] VM
: Dry run. With -confirm, start the RDM services on the VM.

restore-sql [-confirm] [-dump KEY] [-container C] [-db-name N] [-db-user U] [-snapshot-first] [-set-mail-suppression] [-set-datacite-safeguards] VM SOURCE
: Dry run. With -confirm, fetch the newest SQL dump (or -dump), check it and load
  it into the VM's database. The pre-flight checks run first and a failure
  refuses the load. -snapshot-first stops the VM, snapshots it and starts it
  again before loading, so the load can be undone with restore-snapshot. The
  container and the database name and user default to the configuration file or
  are discovered on the VM.

restore-opensearch [-confirm] [-snapshot NAME] [-index-prefix P] [-directory D] [-snapshot-first] [-set-mail-suppression] [-set-datacite-safeguards] VM SOURCE
: Dry run. With -confirm, fetch the newest OpenSearch snapshot (or -snapshot),
  check it and load it into the VM. The pre-flight checks and -snapshot-first
  work as for restore-sql. -index-prefix is the prefix the indices carry in the
  snapshot (default the project's) and -directory is the snapshot repository
  directory on the VM.

check-index-health [-wait DURATION] VM
: Check the RDM log indices after a load. It waits up to -wait (default 5m) for
  a healthy answer; -wait 0 checks once.

show-user-data VM
: Show where production data now is: the VM, and the cache directory on this
  machine.

remove-fetched-backups [-cache DIR] [-confirm]
: Dry run. With -confirm, delete the downloaded backups on this machine.

## Recipes

run-recipe [-apply] [-from STEP] [-confirm] VM RECIPE-DIR [NAME=value]...
: Run an upgrade recipe on the VM: a directory of numbered scripts (NN_name.sh),
  each with a header that says what the step changes. Until -apply it prints
  the plan and runs nothing. With -apply the steps run in order and the run
  stops at the first failure, naming the step to resume from with -from.
  -confirm permits the steps that change the database or the indices. NAME=value
  words are parameters for the steps (capitals and underscores in the name). With
  -json each step leaves one JSON line on standard output. clasm rdm-migration
  run-recipe is the same runner for an EC2 instance.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON.

-confirm
: Do what a dry run only describes. Without it a verb that changes or discards
  state changes nothing.

-purge
: With delete-instance, remove the instance for good.

-apply
: With run-recipe, run the steps; without it the plan is printed.

-from STEP
: With run-recipe, resume at this step.

-cpus N, -memory SIZE, -disk SIZE
: The size of a new instance, such as -cpus 4 -memory 16G -disk 40G.

-image NAME
: The Ubuntu image to launch (default 24.04).

-comment TEXT
: A comment stored with a snapshot.

-wait DURATION, -poll DURATION
: How long to wait in all and how often to check, as durations such as 90s or
  20m. The defaults depend on the verb (see its entry).

-sql-bucket NAME, -os-bucket NAME, -region NAME
: The SQL backup bucket (default sql-backups.library.caltech.edu), the
  OpenSearch backup bucket (default opensearch-backups.library.caltech.edu) and
  their region (default us-west-2).

-dump KEY, -snapshot NAME
: Use this SQL dump (its S3 key) or this OpenSearch snapshot instead of the
  newest.

-skip-sql, -skip-opensearch
: With fetch-backups, do not download the SQL dump or the snapshot.

-n N
: With list-backups, how many dumps to list (default 10).

-cache DIR
: The directory downloaded backups are kept in (default ~/.cache/clasm/fetch).

-set-mail-suppression, -set-datacite-safeguards
: Fix the matching pre-flight check when it fails, keeping the original file as
  .clasm-bak. The application must be restarted afterwards. With the restore
  verbs they act only when -confirm is given.

-require-stopped, -need BYTES
: With run-preflights, also require the RDM services to be stopped, and require
  this many bytes free (0, the default, skips the check).

-snapshot-first
: Before loading, stop the VM, snapshot it and start it again.

-container C, -db-name N, -db-user U, -index-prefix P, -directory D
: Override what is otherwise taken from the configuration file or found on the
  VM.

-help [TOPIC], -version, -license
: Show this help, the page of one verb or topic ({app_name} -help restore-sql),
  the version or the license. The words help, version and license are reserved
  and mean the same as the flags: {app_name} help restore-sql is the same as
  {app_name} -help restore-sql. An unknown topic is a usage error (exit 2) that
  lists the valid ones.

# SIZING A VIRTUAL MACHINE

Unless told otherwise Multipass launches an instance with 1 CPU, 1 GiB of memory
and about 5 GiB of disk. That is far too small for the RDM cloud-init files, and
the failure is quiet: on 2026-11-20 the install died with "No space left on
device" while cloud-init still reported that it was done, and only
/var/log/cloud-init-output.log on the instance showed it.

Use at least -cpus 4 and -disk 40G. For memory, 16G is the recommendation:
docker-services.yml gives OpenSearch a 4 GB heap, and on an 8G instance the
kernel kills it (exit 137, a restart loop) so the application answers 500
(seen 2026-10-13). A Mac with 16 GiB cannot give an instance 16G. -memory 8G
boots and installs, but then OpenSearch's heap must be lowered in that
instance's own checkout; the header of cloud-init-multipass.yaml in the
caltechauthors repository says how, and says never to commit the change.

# PRE-FLIGHT CHECKS

run-preflights runs these on the instance, and restore-sql and restore-opensearch
run them before they load anything. A load is refused (exit 1) if any fails.
Values of credentials are never shown.

mail suppression
: INVENIO_MAIL_SUPPRESS_SEND=True in every .env file, so the instance cannot send
  mail. -set-mail-suppression sets it.

no production credentials
: No AWS, S3, DataCite or mail credentials in the .env files or the environment
  files, which would let the instance act on production. A failure here is
  never fixed automatically: remove the credentials.

datacite registration blocked
: INVENIO_DATACITE_TEST_MODE=True, and the DataCite API hosts resolve to the
  loopback address, so the instance cannot register DOIs.
  -set-datacite-safeguards sets both.

disk space
: At least -need bytes free on the instance. Skipped when -need is 0. The restore
  verbs work out the need from the size of what they load.

application stopped
: The RDM services (rdm, rdm_rest and rdm_celery) are not running. Checked only
  with -require-stopped, and by the restore verbs, which need the application
  stopped while they load. stop-application stops them.

# EXIT STATUS

0
: Success.

1
: The answer is no: no such instance, a pre-flight check or a gate that refused,
  or a state that forbids the action.

2
: A usage error: an unknown verb, a wrong number of arguments, an unknown option,
  or an option placed after an argument.

65
: A download failed verification, or a recipe is wrong.

66
: A file or directory that was named is missing.

69
: Multipass, S3 or the instance's services cannot be reached.

70
: An internal error.

75
: A wait timed out. Trying again may succeed.

78
: ~/.clasm is wrong, or was written by a newer version.

# EXAMPLES

Make a rehearsal instance and wait for it to finish setting itself up.

    clmpm launch-instance-from-cloud-init -cpus 4 -memory 16G -disk 40G rehearse cloud-init-multipass.yaml
    clmpm wait-for-cloud-init -wait 30m rehearse
    clmpm list-instances
    clmpm show-instance-detail rehearse

Keep a clean copy to return to.

    clmpm stop-instance rehearse
    clmpm snapshot-instance -comment before-the-load rehearse clean-boot
    clmpm start-instance rehearse

See what backups there are, and fetch the newest.

    clmpm list-backups caltechauthors-v13
    clmpm fetch-backups caltechauthors-v13

Load them. The first command is a dry run and changes nothing; the second does it.

    clmpm restore-sql -snapshot-first rehearse caltechauthors-v13
    clmpm restore-sql -confirm -snapshot-first rehearse caltechauthors-v13
    clmpm restore-opensearch -confirm rehearse caltechauthors-v13
    clmpm check-index-health -wait 10m rehearse

Check an instance before trusting it, and fix what can be fixed.

    clmpm run-preflights -require-stopped -need 20000000000 rehearse
    clmpm run-preflights -set-mail-suppression -set-datacite-safeguards rehearse

Run an upgrade recipe: first the plan, then the steps. If a step fails, fix the
cause and resume at it.

    clmpm run-recipe rehearse upgrade/v13-to-v14.1 SNAP=before-upgrade
    clmpm run-recipe -apply -confirm rehearse upgrade/v13-to-v14.1 SNAP=before-upgrade
    clmpm run-recipe -apply -confirm -from load rehearse upgrade/v13-to-v14.1 SNAP=before-upgrade

Undo a load, then clean up. The downloaded backups hold production data.

    clmpm restore-snapshot -confirm rehearse clean-boot
    clmpm delete-instance -confirm -purge rehearse
    clmpm remove-fetched-backups -confirm
`

func main() {
	config.Writer = path.Base(os.Args[0]) + " " + clasm.Version
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	d := deps{
		ctx:         ctx,
		client:      multipass.New(),
		newExecutor: func(vm string) executor.Executor { return executor.NewMultipassExecutor(vm) },
		backups:     realBackupDeps(),
	}
	stop2 := run(os.Args[1:], os.Stdout, os.Stderr, d)
	stop()
	os.Exit(stop2)
}

// run executes one clmpm command line and returns its exit code.
func run(args []string, stdout, stderr io.Writer, d deps) int {
	if d.ctx == nil {
		d.ctx = context.Background()
	}
	appName := path.Base(os.Args[0])
	if len(args) == 0 {
		fmt.Fprintf(stderr, "%s: a verb is required\n\n%s\n", appName, verbList)
		return exitUsage
	}
	// -help, -version and -license, their double-dash forms and -h, and the reserved words
	// help, version and license, answer here; `help TOPIC` prints a verb's or a concept's page.
	if handled, code := infoCommand(appName, args, stdout, stderr); handled {
		return code
	}
	verb, rest := args[0], args[1:]
	h, ok := verbs[verb]
	if !ok {
		fmt.Fprintf(stderr, "%s: unknown verb %q\n\n%s\n", appName, verb, verbList)
		return exitUsage
	}
	fsl := flag.NewFlagSet(verb, flag.ContinueOnError)
	fsl.SetOutput(io.Discard)
	asJSON := fsl.Bool("json", false, "print JSON")
	fsl.Bool("text", false, "print text (the default)")
	o := &options{}
	if h.flags != nil {
		h.flags(fsl, o)
	}
	err := fsl.Parse(rest)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintf(stdout, "usage: %s %s [-text|-json] %s\n", appName, verb, h.usage)
		return exitOK
	}
	if err == nil && (fsl.NArg() < h.minArgs || fsl.NArg() > h.maxArgs) {
		err = &usageError{fmt.Sprintf("usage: %s %s [-text|-json] %s", appName, verb, h.usage)}
	} else if err != nil {
		err = &usageError{fmt.Sprintf("%v\nusage: %s %s [-text|-json] %s", err, appName, verb, h.usage)}
	}
	if err == nil {
		err = h.do(d, o, fsl.Args(), cmdOut{w: stdout, errw: stderr, json: *asJSON})
	}
	if err == nil {
		return exitOK
	}
	code, class := classify(err)
	if *asJSON {
		b, _ := json.Marshal(map[string]any{"error": map[string]any{"code": code, "class": class, "message": err.Error()}})
		fmt.Fprintf(stderr, "%s\n", b)
	} else {
		fmt.Fprintf(stderr, "%s: %v\n", appName, err)
	}
	return code
}

// options holds the flags the verbs share.
type options struct {
	cpus                int
	memory, disk, image string
	comment             string
	confirm, purge      bool
	wait, poll          time.Duration

	// backups and restores
	sqlBucket, osBucket, region, dumpKey, snapshotName string
	skipSQL, skipOpenSearch, snapshotFirst             bool
	listN                                              int
	setMail, setDataCite, requireStopped               bool
	need                                               int64
	apply                                              bool
	from                                               string
	cache                                              string
	container, dbName, dbUser, indexPrefix, directory  string
}

type cmdOut struct {
	w    io.Writer
	errw io.Writer // stderr: progress while stdout carries JSON
	json bool
}

func (o cmdOut) printJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(o.w, "%s\n", b)
	return err
}

// done reports a finished action: a line of text, or a JSON object.
func (o cmdOut) done(action, instance, text string) error {
	if o.json {
		return o.printJSON(map[string]any{"action": action, "instance": instance, "result": "ok"})
	}
	_, err := fmt.Fprintln(o.w, text)
	return err
}

type verbDef struct {
	usage            string
	minArgs, maxArgs int
	flags            func(fs *flag.FlagSet, o *options)
	do               func(d deps, o *options, args []string, out cmdOut) error
}

var verbs map[string]verbDef

func init() {
	verbs = map[string]verbDef{
		"list-instances":                  {usage: "", do: doList},
		"show-instance-detail":            {usage: "NAME", minArgs: 1, maxArgs: 1, do: doDetail},
		"launch-instance-from-cloud-init": {usage: "[-cpus N] [-memory SIZE] [-disk SIZE] [-image NAME] NAME CLOUD-INIT-FILE", minArgs: 2, maxArgs: 2, flags: launchFlags, do: doLaunch},
		"start-instance":                  {usage: "NAME", minArgs: 1, maxArgs: 1, do: doStart},
		"stop-instance":                   {usage: "NAME", minArgs: 1, maxArgs: 1, do: doStop},
		"delete-instance":                 {usage: "[-confirm] [-purge] NAME", minArgs: 1, maxArgs: 1, flags: deleteFlags, do: doDelete},
		"clone-instance":                  {usage: "SOURCE NAME", minArgs: 2, maxArgs: 2, do: doClone},
		"snapshot-instance":               {usage: "[-comment TEXT] NAME SNAPSHOT", minArgs: 2, maxArgs: 2, flags: snapshotFlags, do: doSnapshot},
		"restore-snapshot":                {usage: "[-confirm] NAME SNAPSHOT", minArgs: 2, maxArgs: 2, flags: confirmFlag, do: doRestore},
		"list-backups":                    {usage: "[-n N] SOURCE", minArgs: 1, maxArgs: 1, flags: backupFlags, do: doListBackups},
		"fetch-backups":                   {usage: "[-dump KEY] [-snapshot NAME] [-skip-sql] [-skip-opensearch] SOURCE", minArgs: 1, maxArgs: 1, flags: backupFlags, do: doFetchBackups},
		"run-preflights":                  {usage: "[-set-mail-suppression] [-set-datacite-safeguards] [-require-stopped] [-need BYTES] VM", minArgs: 1, maxArgs: 1, flags: preflightFlags, do: doRunPreflights},
		"stop-application":                {usage: "[-confirm] VM", minArgs: 1, maxArgs: 1, flags: confirmFlag, do: doStopApplication},
		"start-application":               {usage: "[-confirm] VM", minArgs: 1, maxArgs: 1, flags: confirmFlag, do: doStartApplication},
		"show-user-data":                  {usage: "[-cache DIR] VM", minArgs: 1, maxArgs: 1, flags: cacheOnlyFlag, do: doShowUserData},
		"remove-fetched-backups":          {usage: "[-cache DIR] [-confirm]", do: doRemoveFetchedBackups, flags: cacheFlag},
		"restore-sql":                     {usage: "[-confirm] [-dump KEY] [-container C] [-db-name N] [-db-user U] [-snapshot-first] [-set-mail-suppression] [-set-datacite-safeguards] VM SOURCE", minArgs: 2, maxArgs: 2, flags: restoreFlags, do: doRestoreSQL},
		"restore-opensearch":              {usage: "[-confirm] [-snapshot NAME] [-index-prefix P] [-directory D] [-snapshot-first] [-set-mail-suppression] [-set-datacite-safeguards] VM SOURCE", minArgs: 2, maxArgs: 2, flags: restoreFlags, do: doRestoreOpenSearch},
		"check-index-health":              {usage: "[-wait DURATION] VM", minArgs: 1, maxArgs: 1, flags: healthFlags, do: doCheckIndexHealth},
		"run-recipe":                      {usage: "[-apply] [-from STEP] [-confirm] VM RECIPE-DIR [NAME=value]...", minArgs: 2, maxArgs: 64, flags: recipeFlags, do: doRunRecipe},
		"wait-for-cloud-init":             {usage: "[-wait DURATION] [-poll DURATION] NAME", minArgs: 1, maxArgs: 1, flags: waitFlags, do: doWait},
	}
	// list-instances takes no arguments: minArgs and maxArgs are already 0.
}

func launchFlags(fs *flag.FlagSet, o *options) {
	fs.IntVar(&o.cpus, "cpus", 0, "number of CPUs")
	fs.StringVar(&o.memory, "memory", "", "memory, such as 8G")
	fs.StringVar(&o.disk, "disk", "", "disk size, such as 80G")
	fs.StringVar(&o.image, "image", "24.04", "image; the RDM cloud-init files target Ubuntu 24.04")
}
func deleteFlags(fs *flag.FlagSet, o *options) {
	fs.BoolVar(&o.confirm, "confirm", false, "do it; without this the command is a dry run")
	fs.BoolVar(&o.purge, "purge", false, "remove the instance permanently")
}
func confirmFlag(fs *flag.FlagSet, o *options) {
	fs.BoolVar(&o.confirm, "confirm", false, "do it; without this the command is a dry run")
}
func snapshotFlags(fs *flag.FlagSet, o *options) {
	fs.StringVar(&o.comment, "comment", "", "a comment stored with the snapshot")
}
func waitFlags(fs *flag.FlagSet, o *options) {
	fs.DurationVar(&o.wait, "wait", 20*time.Minute, "how long to wait in all")
	fs.DurationVar(&o.poll, "poll", 10*time.Second, "pause between checks")
}

func doList(d deps, o *options, args []string, out cmdOut) error {
	instances, err := d.client.List(d.ctx)
	if err != nil {
		return err
	}
	if out.json {
		return out.printJSON(instances)
	}
	tw := tabwriter.NewWriter(out.w, 0, 8, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSTATE\tIPV4\tRELEASE")
	for _, i := range instances {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", i.Name, i.State, strings.Join(i.IPv4, ","), i.Release)
	}
	return tw.Flush()
}

func gib(b int64) string { return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30)) }

func doDetail(d deps, o *options, args []string, out cmdOut) error {
	det, err := d.client.Info(d.ctx, args[0])
	if err != nil {
		return err
	}
	if out.json {
		return out.printJSON(det)
	}
	fmt.Fprintf(out.w, "name:      %s\nstate:     %s\nrelease:   %s\nipv4:      %s\ncpus:      %d\nmemory:    %s of %s\ndisk:      %s of %s\nsnapshots: %d\n",
		det.Name, det.State, det.Release, strings.Join(det.IPv4, ","), det.CPUs,
		gib(det.MemoryUsed), gib(det.MemoryTotal), gib(det.DiskUsed), gib(det.DiskTotal), det.Snapshots)
	return nil
}

func doLaunch(d deps, o *options, args []string, out cmdOut) error {
	err := d.client.Launch(d.ctx, multipass.LaunchOptions{Name: args[0], CloudInit: args[1], CPUs: o.cpus, Memory: o.memory, Disk: o.disk, Image: o.image})
	if err != nil {
		return err
	}
	return out.done("launch-instance-from-cloud-init", args[0], fmt.Sprintf("launched %s; run `clmpm wait-for-cloud-init %s` to wait for cloud-init", args[0], args[0]))
}

func doStart(d deps, o *options, args []string, out cmdOut) error {
	if err := d.client.Start(d.ctx, args[0]); err != nil {
		return err
	}
	return out.done("start-instance", args[0], "started "+args[0])
}

func doStop(d deps, o *options, args []string, out cmdOut) error {
	if err := d.client.Stop(d.ctx, args[0]); err != nil {
		return err
	}
	return out.done("stop-instance", args[0], "stopped "+args[0])
}

func doClone(d deps, o *options, args []string, out cmdOut) error {
	if err := d.client.Clone(d.ctx, args[0], args[1]); err != nil {
		return err
	}
	return out.done("clone-instance", args[1], fmt.Sprintf("cloned %s to %s", args[0], args[1]))
}

func doSnapshot(d deps, o *options, args []string, out cmdOut) error {
	if err := d.client.Snapshot(d.ctx, args[0], args[1], o.comment); err != nil {
		return err
	}
	return out.done("snapshot-instance", args[0], fmt.Sprintf("snapshot %s taken of %s", args[1], args[0]))
}

// dryRun prints what a confirmed run would do, as text or JSON.
func (o cmdOut) dryRun(action, instance, text string) error {
	if o.json {
		return o.printJSON(map[string]any{"action": action, "instance": instance, "dry_run": true})
	}
	_, err := fmt.Fprintln(o.w, "Dry run: "+text+" Nothing was changed; add -confirm to do it.")
	return err
}

func doDelete(d deps, o *options, args []string, out cmdOut) error {
	name := args[0]
	if !o.confirm {
		det, err := d.client.Info(d.ctx, name)
		if err != nil {
			return err
		}
		how := "would delete"
		if o.purge {
			how = "would delete and purge"
		}
		return out.dryRun("delete-instance", name, fmt.Sprintf("%s %s (%s, snapshots: %d).", how, name, det.State, det.Snapshots))
	}
	if err := d.client.Delete(d.ctx, name, o.purge); err != nil {
		return err
	}
	return out.done("delete-instance", name, "deleted "+name)
}

func doRestore(d deps, o *options, args []string, out cmdOut) error {
	name, snap := args[0], args[1]
	if !o.confirm {
		return out.dryRun("restore-snapshot", name, fmt.Sprintf("would discard %s's current state and restore snapshot %s.", name, snap))
	}
	if err := d.client.Restore(d.ctx, name, snap, true); err != nil {
		return err
	}
	return out.done("restore-snapshot", name, fmt.Sprintf("restored %s to snapshot %s", name, snap))
}

func doWait(d deps, o *options, args []string, out cmdOut) error {
	res, err := multipass.WaitForCloudInit(d.ctx, d.newExecutor(args[0]), o.wait, o.poll)
	if err != nil {
		return err
	}
	if out.json {
		return out.printJSON(map[string]any{"instance": args[0], "status": res.Status, "errors": res.Errors})
	}
	fmt.Fprintf(out.w, "cloud-init on %s: %s\n", args[0], res.Status)
	return nil
}
