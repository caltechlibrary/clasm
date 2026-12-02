%clmpm-wait-for-cloud-init(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-wait-for-cloud-init -- wait until cloud-init has finished

# SYNOPSIS

clmpm wait-for-cloud-init [-text|-json] [-wait DURATION] [-poll DURATION] NAME

# DESCRIPTION

Wait until cloud-init has finished on the instance and report its status. It gives up after -wait with exit 75, checking every -poll.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-wait DURATION
: How long to wait in all (default 20m). After that the command gives up with exit 75.

-poll DURATION
: How long to pause between checks (default 10s).

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm wait-for-cloud-init -wait 30m rehearse

# SEE ALSO

clmpm(1), clmpm-launch-instance-from-cloud-init(1), clmpm-exit-codes(7)
