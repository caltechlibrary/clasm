%clmpm-snapshot-instance(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-snapshot-instance -- snapshot a stopped instance

# SYNOPSIS

clmpm snapshot-instance [-text|-json] [-comment TEXT] NAME SNAPSHOT

# DESCRIPTION

Take a snapshot of a stopped instance. Return to it later with restore-snapshot.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-comment TEXT
: A comment stored with the snapshot.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm snapshot-instance -comment before-the-load rehearse clean-boot

# SEE ALSO

clmpm(1), clmpm-restore-snapshot(1), clmpm-exit-codes(7)
