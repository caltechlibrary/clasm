%clasm-rdm-migration(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-rdm-migration -- run an upgrade recipe on an EC2 instance

# SYNOPSIS

clasm rdm-migration run-recipe [-text|-json] [--apply] [--from STEP] [--confirm INSTANCE]... INSTANCE RECIPE-DIR [NAME=value]...

# DESCRIPTION

This domain has no menu; it is command line only. run-recipe runs an upgrade recipe
on an instance over SSM, and clmpm run-recipe runs the same recipe on a Multipass
VM. A recipe is a directory of numbered shell scripts that lives in the RDM
repository, on the branch being upgraded, for example upgrade/v13-to-v14/. clasm
owns the plumbing; the scripts hold what differs between releases. A person can run
any script by hand without clasm.

Files named NN_name.sh (two or more digits) are the steps, run in the order of the
number. Any other file is ignored, and the plan lists it so a mistyped name does not
vanish. A script starts with header lines in its leading comment block, and a script
without them is refused.

`# step: NAME`
: Required. The name --from and the log use.

`# changes: nothing|database|indices|host`
: Required. What the step changes; a comma list is allowed.

`# timeout: SECONDS`
: The ceiling for the step. Default 600.

`# detached: yes`
: Run the step in the background with a log and a finish marker, and poll it.

`# user: root|ubuntu`
: Who runs the step. Default root.

Without --apply nothing runs: the plan is printed, with what the production gate
would stop. Parameters are NAME=value, exported to every step along with APPLY=yes,
which --apply sets. A name is capitals, digits and underscores; a value is letters,
digits and . _ : / @ = + , - only.

The gate: on an instance whose live Environment tag is production or staged, a step
whose header says database or indices is refused unless --confirm INSTANCE is given,
and the refusal comes before any step runs. Test and development instances need no
--confirm.

The log: each step leaves one JSON line (step, file, start, seconds, exit_class,
exit_code, counts). A step reports a count by printing COUNT name=value; nothing else
it prints is copied into the line. The whole output is shown and kept on the host
under /var/tmp/clasm-recipe/RUN/. The run stops at the first failure and names the
step to resume from.

# COMMANDS

run-recipe
: As in the synopsis.

# OPTIONS

--apply
: Run the steps.

--from STEP
: Resume at this step.

--confirm INSTANCE
: Permit database and index steps on a production or staged instance.

-text, -json
: With -json each step leaves a JSON line on standard output and the progress goes to
  standard error.

# EXIT STATUS

0 ok; 1 the gate refused, or a step exited 1; 2 usage; 65 a bad recipe, or a step
exited 65; 66 the recipe directory is missing; 69 the instance could not be reached,
or a step timed out; 70 a step exited with a code outside the table. Any other table
code is the step's own. See clasm-exit-codes(7).

# EXAMPLES

    clasm rdm-migration run-recipe caltechauthors-test-v14 upgrade/v13-to-v14 SNAP=rdm-20261118
    clasm rdm-migration run-recipe --apply -json caltechauthors-test-v14 upgrade/v13-to-v14 SNAP=rdm-20261118
    clasm rdm-migration run-recipe --apply --from load caltechauthors-test-v14 upgrade/v13-to-v14 SNAP=rdm-20261118

# SEE ALSO

clasm(1), clasm-exit-codes(7), clmpm-run-recipe(1)
