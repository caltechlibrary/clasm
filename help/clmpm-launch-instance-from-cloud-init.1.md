%clmpm-launch-instance-from-cloud-init(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-launch-instance-from-cloud-init -- create an instance from a cloud-init file

# SYNOPSIS

clmpm launch-instance-from-cloud-init [-text|-json] [-cpus N] [-memory SIZE] [-disk SIZE] [-image NAME] NAME CLOUD-INIT-FILE

# DESCRIPTION

Create an instance from a cloud-init file. It returns when Multipass has launched the instance, not when cloud-init has finished: follow it with wait-for-cloud-init.

Without -cpus, -memory and -disk Multipass gives the instance far too little for the RDM cloud-init files, and the failure is quiet. See clmpm-sizing(7).

Exit 66 if the cloud-init file does not exist.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-cpus N
: Number of CPUs. Multipass's default is 1, too few for the RDM cloud-init files; use at least 4.

-memory SIZE
: Memory, such as 16G. Multipass's default is 1 GiB.

-disk SIZE
: Disk size, such as 40G. Multipass's default is about 5 GiB.

-image NAME
: The Ubuntu image to launch (default 24.04, which the RDM cloud-init files target).

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm launch-instance-from-cloud-init -cpus 4 -memory 16G -disk 40G rehearse cloud-init-multipass.yaml

# SEE ALSO

clmpm(1), clmpm-wait-for-cloud-init(1), clmpm-sizing(7), clmpm-exit-codes(7)
