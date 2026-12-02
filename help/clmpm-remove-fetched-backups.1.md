%clmpm-remove-fetched-backups(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-remove-fetched-backups -- delete the downloaded backups on this machine

# SYNOPSIS

clmpm remove-fetched-backups [-text|-json] [-cache DIR] [-confirm]

# DESCRIPTION

Delete the backups that fetch-backups downloaded to this machine. It is a dry run until it is given -confirm: it says what it would do and changes nothing.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-cache DIR
: The directory downloaded backups are kept in (default ~/.cache/clasm/fetch).

-confirm
: Do what the dry run only describes. Without it nothing changes.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm remove-fetched-backups
    clmpm remove-fetched-backups -confirm

# SEE ALSO

clmpm(1), clmpm-fetch-backups(1), clmpm-exit-codes(7)
