%clmpm-clone-instance(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-clone-instance -- copy a stopped instance

# SYNOPSIS

clmpm clone-instance [-text|-json] SOURCE NAME

# DESCRIPTION

Copy a stopped instance to a new instance. Exit 1 if SOURCE is running or does not exist.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm clone-instance rehearse rehearse-2

# SEE ALSO

clmpm(1), clmpm-snapshot-instance(1), clmpm-exit-codes(7)
