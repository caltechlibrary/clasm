%clmpm-sizing(7) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-sizing -- how big a Multipass virtual machine must be for the RDM cloud-init files

# DESCRIPTION

Unless told otherwise Multipass launches an instance with 1 CPU, 1 GiB of memory
and about 5 GiB of disk. That is far too small for the RDM cloud-init files, and
the failure is quiet: on 2026-11-20 the install died with "No space left on
device" while cloud-init still reported that it was done, and only
/var/log/cloud-init-output.log on the instance showed it.

Use at least -cpus 4 and -disk 40G. For memory, 16G is the recommendation:
docker-services.yml gives OpenSearch a 4 GB heap, and on an 8G instance the
kernel kills it (exit 137, a restart loop) so the application answers 500
(seen 2026-10-13).

A Mac with 16 GiB cannot give an instance 16G. -memory 8G boots and installs,
but then OpenSearch's heap must be lowered in that instance's own checkout; the
header of cloud-init-multipass.yaml in the caltechauthors repository says how,
and says never to commit the change.

# OPTIONS

-cpus N
: Number of CPUs. At least 4.

-memory SIZE
: Memory. 16G recommended; 8G needs OpenSearch's heap lowered.

-disk SIZE
: Disk size. At least 40G.

# EXAMPLES

    clmpm launch-instance-from-cloud-init -cpus 4 -memory 16G -disk 40G rehearse cloud-init-multipass.yaml

# SEE ALSO

clmpm(1), clmpm-launch-instance-from-cloud-init(1)
