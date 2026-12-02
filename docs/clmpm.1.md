%clmpm(1) user manual | version 0.0.14 366ab95
% R. S. Doiel
% 2026-12-02

# NAME

clmpm -- manage Multipass virtual machines for Invenio RDM rehearsals

# SYNOPSIS

clmpm VERB [-text|-json] \[OPTIONS\] [ARGUMENTS]

clmpm help [TOPIC] | version | license

clmpm -help [TOPIC] | -version | -license

# DESCRIPTION

clmpm is the Multipass companion of clasm. It creates, snapshots and clones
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
: Show this help, the page of one verb or topic (clmpm -help restore-sql),
  the version or the license. The words help, version and license are reserved
  and mean the same as the flags: clmpm help restore-sql is the same as
  clmpm -help restore-sql. An unknown topic is a usage error (exit 2) that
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

