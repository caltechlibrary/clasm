%clmpm-start-instance(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-start-instance -- start a stopped instance

# SYNOPSIS

clmpm start-instance [-text|-json] NAME

# DESCRIPTION

Start a stopped instance.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm start-instance rehearse

# SEE ALSO

clmpm(1), clmpm-stop-instance(1), clmpm-exit-codes(7)
