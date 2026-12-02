%clmpm-restore-opensearch(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-restore-opensearch -- load a production OpenSearch snapshot into a VM

# SYNOPSIS

clmpm restore-opensearch [-text|-json] [-confirm] [-snapshot NAME] [-index-prefix P] [-directory D] [-snapshot-first] [-set-mail-suppression] [-set-datacite-safeguards] VM SOURCE

# DESCRIPTION

Fetch the newest OpenSearch snapshot of SOURCE (or the one named with -snapshot), check it and load it into the instance. It is a dry run until it is given -confirm: it says what it would do and changes nothing.

The pre-flight checks and -snapshot-first work as for restore-sql.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-confirm
: Do what the dry run only describes. Without it nothing changes.

-snapshot NAME
: Use this OpenSearch snapshot instead of the newest.

-index-prefix P
: The prefix the indices carry in the snapshot (default the project's).

-directory D
: The snapshot repository directory on the VM.

-snapshot-first
: Before loading, stop the VM, snapshot it and start it again, so the load can be undone with restore-snapshot.

-set-mail-suppression
: Set INVENIO_MAIL_SUPPRESS_SEND=True when it is not, keeping the original file as .clasm-bak. Restart the application afterwards.

-set-datacite-safeguards
: Set DataCite test mode and block its API hosts when they are not, keeping the original file as .clasm-bak. Restart the application afterwards.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm restore-opensearch rehearse caltechauthors-v13
    clmpm restore-opensearch -confirm rehearse caltechauthors-v13

# SEE ALSO

clmpm(1), clmpm-restore(7), clmpm-preflight(7), clmpm-check-index-health(1), clmpm-restore-sql(1), clmpm-exit-codes(7)
