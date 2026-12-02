%clmpm-check-index-health(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-check-index-health -- check the RDM indices after a load

# SYNOPSIS

clmpm check-index-health [-text|-json] [-wait DURATION] VM

# DESCRIPTION

Check the RDM log indices after a load. It waits for a healthy answer and gives up after -wait.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-wait DURATION
: How long to wait for a healthy answer (default 5m). -wait 0 checks once.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm check-index-health -wait 10m rehearse

# SEE ALSO

clmpm(1), clmpm-restore-opensearch(1), clmpm-exit-codes(7)
