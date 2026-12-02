%clmpm-list-backups(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-list-backups -- list the SQL dumps and OpenSearch snapshots in S3

# SYNOPSIS

clmpm list-backups [-text|-json] [-n N] SOURCE

# DESCRIPTION

List the SQL dumps in the SQL bucket and the OpenSearch snapshots in the OpenSearch bucket, newest first. SOURCE is the name under which they are filed, such as caltechauthors-v13. Read-only.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-n N
: How many SQL dumps to list (default 10).

-sql-bucket NAME
: The SQL backup bucket (default sql-backups.library.caltech.edu).

-os-bucket NAME
: The OpenSearch backup bucket (default opensearch-backups.library.caltech.edu).

-region NAME
: The buckets' region (default us-west-2).

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm list-backups caltechauthors-v13
    clmpm list-backups -n 3 -json caltechauthors-v13

# SEE ALSO

clmpm(1), clmpm-fetch-backups(1), clmpm-exit-codes(7)
