%clmpm-run-preflights(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-run-preflights -- check that a VM is safe to load production data into

# SYNOPSIS

clmpm run-preflights [-text|-json] [-set-mail-suppression] [-set-datacite-safeguards] [-require-stopped] [-need BYTES] VM

# DESCRIPTION

Run the pre-flight checks on the instance and report each one; see clmpm-preflight(7) for what they are. Exit 1 if any fails. With -set-mail-suppression or -set-datacite-safeguards the matching check is fixed first and then read again. Values of credentials are never shown.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-set-mail-suppression
: Set INVENIO_MAIL_SUPPRESS_SEND=True when it is not, keeping the original file as .clasm-bak. Restart the application afterwards.

-set-datacite-safeguards
: Set DataCite test mode and block its API hosts when they are not, keeping the original file as .clasm-bak. Restart the application afterwards.

-require-stopped
: Also require the RDM services to be stopped.

-need BYTES
: Require this many bytes free on the instance; 0, the default, skips the check.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm run-preflights rehearse
    clmpm run-preflights -require-stopped -need 20000000000 rehearse
    clmpm run-preflights -set-mail-suppression -set-datacite-safeguards rehearse

# SEE ALSO

clmpm(1), clmpm-preflight(7), clmpm-exit-codes(7)
