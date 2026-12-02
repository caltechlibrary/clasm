%clmpm-show-user-data(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-show-user-data -- show where production data now is

# SYNOPSIS

clmpm show-user-data [-text|-json] [-cache DIR] VM

# DESCRIPTION

Show where production data now is: the instance, and the cache directory on this machine. Use it to know what must be cleaned up.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-cache DIR
: The directory downloaded backups are kept in (default ~/.cache/clasm/fetch).

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm show-user-data rehearse

# SEE ALSO

clmpm(1), clmpm-remove-fetched-backups(1), clmpm-exit-codes(7)
