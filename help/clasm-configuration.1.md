%clasm-configuration(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-configuration -- clasm's own settings in ~/.clasm

# SYNOPSIS

clasm configuration

clasm configuration show-current-config [-text|-json]

clasm [-config FILE] ...

# DESCRIPTION

An optional YAML file holds clasm's own operational settings: which regions to work
in, backup directory rules, the RDM Postgres rules, the Origin tag convention and
the security groups for cloud-init extraction. It never holds AWS credentials or
profile selection; those stay the AWS SDK's responsibility. clmpm reads the same
file.

The Configuration menu is Show current config, Edit regions, Edit backup directory
rules, Edit RDM Postgres config, Edit Origin tag config, Edit cloud-init extraction
security groups and Save. Edits are made to a working copy and nothing is written
until Save; quitting with unsaved changes warns first. A change to the regions takes
effect the next time clasm starts.

The file is ~/.clasm, or the path given with -config. It is a file: a directory at
that path (an old installer left an empty one) is treated as no config file, with a
warning on standard error, and `rmdir ~/.clasm` removes it. Save replaces an empty
directory with the file and never removes one that holds anything. A file written by
a newer version is refused (exit 78).

# COMMANDS

show-current-config [-text|-json]
: Print the settings in effect.

# OPTIONS

-config FILE
: Use this file instead of ~/.clasm.

-text, -json
: The output format (clasm-cli(7)).

# EXIT STATUS

78 when the file is wrong or newer than this version; otherwise see
clasm-exit-codes(7).

# EXAMPLES

    clasm configuration show-current-config -json

# SEE ALSO

clasm(1), clasm-cli(7), clasm-exit-codes(7), clasm-iam(1)
