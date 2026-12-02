%clmpm-preflight(7) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-preflight -- the checks that keep production credentials, mail and DataCite registration away from a VM

# DESCRIPTION

run-preflights runs these checks on the instance, and restore-sql and
restore-opensearch run them before they load anything. A load is refused (exit 1)
if any fails. Values of credentials are never shown.

The checks, by name, are as follows.

mail suppression
: INVENIO_MAIL_SUPPRESS_SEND=True in every .env file, so the instance cannot send
  mail. -set-mail-suppression sets it.

no production credentials
: No AWS, S3, DataCite or mail credentials in the .env files or the environment
  files, which would let the instance act on production. A failure here is
  never fixed automatically: remove the credentials.

datacite registration blocked
: INVENIO_DATACITE_TEST_MODE=True, and the DataCite API hosts resolve to the
  loopback address, so the instance cannot register DOIs.
  -set-datacite-safeguards sets both.

disk space
: At least -need bytes free on the instance. Skipped when -need is 0. The restore
  verbs work out the need from the size of what they load.

application stopped
: The RDM services (rdm, rdm_rest and rdm_celery) are not running. Checked only
  with -require-stopped, and by the restore verbs, which need the application
  stopped while they load. stop-application stops them.

# OPTIONS

-set-mail-suppression, -set-datacite-safeguards
: Fix the matching check when it fails, keeping the original file as .clasm-bak.
  The application must be restarted afterwards. With the restore verbs they act
  only when -confirm is given.

-require-stopped
: With run-preflights, also require the RDM services to be stopped.

-need BYTES
: With run-preflights, require this many bytes free (0, the default, skips the
  check).

# EXAMPLES

    clmpm run-preflights -require-stopped -need 20000000000 rehearse
    clmpm run-preflights -set-mail-suppression -set-datacite-safeguards rehearse

# SEE ALSO

clmpm(1), clmpm-run-preflights(1)
