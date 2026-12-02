%clmpm-fetch-backups(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-fetch-backups -- download and verify the newest backups

# SYNOPSIS

clmpm fetch-backups [-text|-json] [-dump KEY] [-snapshot NAME] [-skip-sql] [-skip-opensearch] SOURCE

# DESCRIPTION

Download the newest SQL dump and the newest OpenSearch snapshot, or the ones named with -dump and -snapshot, into the cache directory and verify them. A download that fails verification is exit 65.

The downloads hold production data. Remove them when finished with remove-fetched-backups.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-dump KEY
: Use this SQL dump, by its S3 key, instead of the newest.

-snapshot NAME
: Use this OpenSearch snapshot instead of the newest.

-skip-sql
: Do not download the SQL dump.

-skip-opensearch
: Do not download the OpenSearch snapshot.

-sql-bucket NAME
: The SQL backup bucket (default sql-backups.library.caltech.edu).

-os-bucket NAME
: The OpenSearch backup bucket (default opensearch-backups.library.caltech.edu).

-region NAME
: The buckets' region (default us-west-2).

-cache DIR
: The directory downloaded backups are kept in (default ~/.cache/clasm/fetch).

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm fetch-backups caltechauthors-v13
    clmpm fetch-backups -skip-opensearch caltechauthors-v13

# SEE ALSO

clmpm(1), clmpm-list-backups(1), clmpm-remove-fetched-backups(1), clmpm-exit-codes(7)
