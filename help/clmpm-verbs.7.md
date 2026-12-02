%clmpm-verbs(7) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-verbs -- every clmpm verb, grouped, with what each does

# DESCRIPTION

clmpm VERB [-text|-json] [OPTIONS] [ARGUMENTS]. Options go before the arguments.
`clmpm help VERB` shows the page for one verb. In the entries NAME and VM are the
name of a Multipass instance and SOURCE is the name under which the SQL dumps and
OpenSearch snapshots are filed in the S3 buckets, such as caltechauthors-v13.

## Instances

list-instances
: show every instance

show-instance-detail NAME
: show one instance's state and resources

launch-instance-from-cloud-init NAME CLOUD-INIT-FILE
: create an instance (-cpus -memory -disk -image)

wait-for-cloud-init NAME
: wait until cloud-init finishes (-wait -poll)

start-instance NAME
: start a stopped instance

stop-instance NAME
: stop a running instance

clone-instance SOURCE NAME
: copy a stopped instance

snapshot-instance NAME SNAPSHOT
: snapshot a stopped instance (-comment)

restore-snapshot NAME SNAPSHOT
: dry run; -confirm discards current state and restores

delete-instance NAME
: dry run; -confirm deletes, -purge removes for good

## Backups and restores

list-backups SOURCE
: list the SQL dumps and OpenSearch snapshots in S3 (read-only)

fetch-backups SOURCE
: download and verify the newest of each (-dump -snapshot)

run-preflights VM
: mail, credentials, DataCite, disk, services stopped

stop-application VM
: dry run; -confirm stops the RDM services

start-application VM
: dry run; -confirm starts them

restore-sql VM SOURCE
: dry run; -confirm fetches, checks and loads a dump

restore-opensearch VM SOURCE
: dry run; -confirm fetches, checks and loads a snapshot

check-index-health VM
: the RDM log indices after a load

show-user-data VM
: where the production data now is

remove-fetched-backups
: dry run; -confirm deletes the downloads on this machine

## Recipes

run-recipe VM DIR [NAME=value]...
: run an upgrade recipe: dry run until -apply; -confirm permits database and index
  steps; -from resumes

# EXAMPLES

    clmpm help restore-sql
    clmpm help restore

# SEE ALSO

clmpm(1), clmpm-restore(7), clmpm-exit-codes(7)
