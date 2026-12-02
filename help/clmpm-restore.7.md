%clmpm-restore(7) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-restore -- loading production data into a virtual machine, step by step

# DESCRIPTION

To rehearse an upgrade on real data, load the newest SQL dump and OpenSearch
snapshot from S3 into a Multipass instance. Each step below is a verb with its
own page. Every verb that changes or discards state is a dry run until it is
given -confirm; run it once without, read what it would do, then run it again
with -confirm.

1. Make the instance and wait for it to finish setting itself up
   (launch-instance-from-cloud-init, wait-for-cloud-init). Size it as clmpm-sizing(7)
   says.

2. Snapshot it while it is clean (stop-instance, snapshot-instance,
   start-instance) so that everything below can be undone with restore-snapshot.

3. See what backups there are, and download and verify the newest
   (list-backups, fetch-backups). The downloads hold production data.

4. Check that the instance cannot reach production (run-preflights; see
   clmpm-preflight(7)). The restore verbs run these themselves and refuse on a
   failure.

5. Stop the application, load the SQL dump and the OpenSearch snapshot, start the
   application (stop-application, restore-sql, restore-opensearch,
   start-application). -snapshot-first on a restore verb takes the safety snapshot
   for you.

6. Check the indices (check-index-health).

7. When finished, undo the load or delete the instance, and remove the downloads
   (restore-snapshot, delete-instance, remove-fetched-backups). show-user-data says
   where production data now is.

# EXAMPLES

    clmpm list-backups caltechauthors-v13
    clmpm fetch-backups caltechauthors-v13
    clmpm restore-sql -snapshot-first rehearse caltechauthors-v13
    clmpm restore-sql -confirm -snapshot-first rehearse caltechauthors-v13
    clmpm restore-opensearch -confirm rehearse caltechauthors-v13
    clmpm check-index-health -wait 10m rehearse
    clmpm restore-snapshot -confirm rehearse clean-boot
    clmpm remove-fetched-backups -confirm

# SEE ALSO

clmpm(1), clmpm-preflight(7), clmpm-sizing(7)
