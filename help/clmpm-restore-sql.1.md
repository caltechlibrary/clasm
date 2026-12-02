%clmpm-restore-sql(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-restore-sql -- load a production SQL dump into a VM

# SYNOPSIS

clmpm restore-sql [-text|-json] [-confirm] [-dump KEY] [-container C] [-db-name N] [-db-user U] [-snapshot-first] [-set-mail-suppression] [-set-datacite-safeguards] VM SOURCE

# DESCRIPTION

Fetch the newest SQL dump of SOURCE (or the one named with -dump), check it and load it into the instance's database. It is a dry run until it is given -confirm: it says what it would do and changes nothing.

The pre-flight checks run first and a failure refuses the load. The container and the database name and user default to the configuration file or are discovered on the instance. The application must be stopped while the dump loads; see stop-application.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-confirm
: Do what the dry run only describes. Without it nothing changes.

-dump KEY
: Use this SQL dump, by its S3 key, instead of the newest.

-container C
: The Postgres container; default from the configuration file or discovered on the VM.

-db-name N
: The database name; default from the configuration file or the project's.

-db-user U
: The database user; default from the configuration file or the project's.

-snapshot-first
: Before loading, stop the VM, snapshot it and start it again, so the load can be undone with restore-snapshot.

-set-mail-suppression
: Set INVENIO_MAIL_SUPPRESS_SEND=True when it is not, keeping the original file as .clasm-bak. Restart the application afterwards.

-set-datacite-safeguards
: Set DataCite test mode and block its API hosts when they are not, keeping the original file as .clasm-bak. Restart the application afterwards.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm restore-sql -snapshot-first rehearse caltechauthors-v13
    clmpm restore-sql -confirm -snapshot-first rehearse caltechauthors-v13

# SEE ALSO

clmpm(1), clmpm-restore(7), clmpm-preflight(7), clmpm-restore-opensearch(1), clmpm-exit-codes(7)
