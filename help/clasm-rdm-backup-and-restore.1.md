%clasm-rdm-backup-and-restore(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-rdm-backup-and-restore -- the Invenio RDM SQL and OpenSearch backup, restore and index-health lifecycle

# SYNOPSIS

clasm rdm-backup-and-restore

clasm rdm-backup-and-restore ACTION [OPTIONS] [ARGUMENTS]

# DESCRIPTION

This domain runs the RDM backup and restore operations on an instance over SSM, so
the instance must be SSM-reachable and have the AWS CLI installed; clasm checks for
the CLI first and reports one error. The menu is grouped generate, archive, restore,
with SQL before OpenSearch in each pair: Generate SQL Backup, Archive SQL Backups to
S3 (and trim local copies), Archive OpenSearch Snapshot to S3, Restore SQL Backup
from S3, Restore OpenSearch Snapshot from S3, RDM Index Health, Install Index
Templates and Convert Log Indices.

The two Restore actions replace data on the target, so they are gated behind typing
the exact instance ID or Name tag, and neither remembers the last target. Restore
OpenSearch also puts right what a restore without global state leaves missing: the
index templates and the data streams of the audit log and job logs. Its exit status
is the index health check's.

An action's instance argument matches an instance's Name tag first and then its
instance ID; it is an error, never a guess, if either matches more than one.

File ownership. SSM runs commands as root, so every action that writes into a backup
directory makes it belong to the ubuntu user. The SQL backup directory is created as
ubuntu:www-data with mode 0770 only if missing; an existing directory is left as it
is, and only the dump just made is handed to ubuntu (mode 0664). The OpenSearch
directory is ubuntu:ubuntu 0775, created or repaired before use. clasm never deletes
or recurses into what is there, and refuses `/` or a relative path. Both OpenSearch
actions require ubuntu to be uid 1000 on the instance, and stop before changing
anything if it is not.

A restore is a dry run unless confirmed. With --confirm INSTANCE it runs without a
prompt; the value must equal the target's ID or Name tag exactly. Without it, a
terminal is asked, and with no terminal (cron, a pipe) the plan is printed, "Nothing
was changed" is said, and the exit status is 0 without waiting for input.

Restore SQL also guards the file locations the dump carries. A restored database
points at the content bucket (for CaltechAUTHORS s3://caltechauthors); an instance
that can write to that bucket would write to production's content. The restore reads
the locations from the dump, and refuses until each bucket the instance can write to
is named with its own --confirm BUCKET.

# COMMANDS

generate-sql-backup INSTANCE DIRECTORY
: Write a gzipped pg_dump of the instance's RDM database into DIRECTORY on the
  instance, named CONTAINER-DATABASE-DATE.sql.gz. The container and database are
  discovered on the instance and remembered in ~/.clasm. A second run on the same
  day replaces that day's dump. Needs Docker, not the AWS CLI.

archive-sql-backups-to-s3 INSTANCE DIRECTORY BUCKET TRIM-DAYS-OR-""
: Copy the dumps to the bucket, verify each upload independently, and optionally
  delete the verified local copies and fstrim the volume. An empty TRIM keeps every
  local copy, 0 deletes every file archived, a positive number deletes only files
  older than that many days.

archive-opensearch-snapshot-to-s3 INSTANCE DIRECTORY BUCKET CLEANUP-DAYS-OR-""
: The same for OpenSearch's snapshot directory. CLEANUP governs deleting the
  instance's own previously archived snapshots already in S3; an empty string skips
  it, and 0 is not valid.

restore-sql-backup-from-s3 [--confirm INSTANCE] [--confirm BUCKET]... INSTANCE BUCKET SOURCE BACKUP-KEY-OR-NAME-OR-LATEST
: Restore a SQL dump. BACKUP is a full key, a file name, or latest.

restore-opensearch-snapshot-from-s3 [--confirm INSTANCE] INSTANCE DIRECTORY BUCKET SOURCE SNAPSHOT-NAME-OR-LATEST INDEX-PREFIX
: Restore an OpenSearch snapshot. SOURCE is the S3 prefix it was archived under
  (another instance's name when restoring a production backup onto a test box);
  INDEX-PREFIX is the name the indices carry inside the snapshot, such as
  caltechauthors and not caltechauthors-v13. They are different values.

rdm-index-health [-text|-json] [-wait DURATION] INSTANCE
: Read-only, safe on production. Fails on a missing index template the app would
  install, on the audit log or job logs being a plain index or an orphaned .ds-
  backing index instead of a data stream, on a field mapped as text where keyword is
  right, and on a failed shard in the admin page's own query. Waits up to -wait
  (default 5m, 0 checks once) for OpenSearch to answer after a boot. Exit 1 when a
  problem was found; the report is still printed.

install-index-templates [-text|-json] [-wait DURATION] INSTANCE
: Install the missing index templates by running the app's own routine as the service
  user, so they match the installed RDM version. It never overwrites a template, so
  a run with nothing missing changes nothing and exits 0. Run rdm-index-health
  afterwards.

convert-log-indices [-text|-json] [-wait DURATION] [--confirm INSTANCE] INSTANCE
: Turn the audit log and job logs back into real data streams, copies first. Run
  install-index-templates first. The copies are kept, named in the output, and never
  deleted by clasm. A state clasm will not convert is refused with the reason and
  nothing is changed. On a production instance it is a dry run unless confirmed.

# OPTIONS

--confirm INSTANCE
: Run without a prompt; see DESCRIPTION. Repeatable on restore-sql-backup-from-s3,
  one per bucket the file-location guard names.

-wait DURATION
: How long to wait for OpenSearch to answer, as a duration such as 90s or 5m.

-text, -json
: The output format. With -json an error is an object {"error":{"class","code","message"}}.

# EXIT STATUS

See clasm-exit-codes(7). For the index forms: 0 healthy or done or nothing to do; 1 a
problem or a refusal; 2 usage; 65 the instance's output could not be read; 66 no
app, uv or .env found on the instance; 69 the instance or its OpenSearch did not
answer; 70 internal.

# EXAMPLES

    clasm rdm-backup-and-restore generate-sql-backup caltechauthors-v13 /opt/rdm_sql_backups
    clasm rdm-backup-and-restore archive-sql-backups-to-s3 caltechauthors-v13 /opt/rdm_sql_backups s3://sql-backups.library.caltech.edu ""
    clasm rdm-backup-and-restore rdm-index-health -json -wait 0 caltechauthors-v13 | jq .problems
    clasm rdm-backup-and-restore install-index-templates caltechauthors-test-v13
    clasm rdm-backup-and-restore convert-log-indices caltechauthors-test-v13

# SEE ALSO

clasm(1), clasm-cli(7), clasm-exit-codes(7), clasm-rdm-migration(1), clmpm-restore(7)
