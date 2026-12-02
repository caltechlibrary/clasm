%clmpm-restore-snapshot(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-restore-snapshot -- discard an instance's state and restore a snapshot

# SYNOPSIS

clmpm restore-snapshot [-text|-json] [-confirm] NAME SNAPSHOT

# DESCRIPTION

Discard the instance's current state and restore a snapshot. It is a dry run until it is given -confirm: it says what it would do and changes nothing.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-confirm
: Do what the dry run only describes. Without it nothing changes.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm restore-snapshot rehearse clean-boot
    clmpm restore-snapshot -confirm rehearse clean-boot

# SEE ALSO

clmpm(1), clmpm-snapshot-instance(1), clmpm-exit-codes(7)
