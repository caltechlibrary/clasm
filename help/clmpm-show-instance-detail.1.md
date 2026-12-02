%clmpm-show-instance-detail(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-show-instance-detail -- show one instance's state and resources

# SYNOPSIS

clmpm show-instance-detail [-text|-json] NAME

# DESCRIPTION

Show one instance's state, release, CPUs, memory and disk (used of total) and how many snapshots it has.
Exit 1 if there is no such instance.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm show-instance-detail rehearse

# SEE ALSO

clmpm(1), clmpm-list-instances(1), clmpm-exit-codes(7)
