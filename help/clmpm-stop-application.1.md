%clmpm-stop-application(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-stop-application -- stop the RDM services on a VM

# SYNOPSIS

clmpm stop-application [-text|-json] [-confirm] VM

# DESCRIPTION

Stop the RDM services on the instance. It is a dry run until it is given -confirm: it says what it would do and changes nothing.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-confirm
: Do what the dry run only describes. Without it nothing changes.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm stop-application rehearse
    clmpm stop-application -confirm rehearse

# SEE ALSO

clmpm(1), clmpm-start-application(1), clmpm-exit-codes(7)
