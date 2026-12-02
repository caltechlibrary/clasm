%clmpm-run-recipe(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-run-recipe -- run an upgrade recipe on a VM

# SYNOPSIS

clmpm run-recipe [-text|-json] [-apply] [-from STEP] [-confirm] VM RECIPE-DIR [NAME=value]...

# DESCRIPTION

Run an upgrade recipe on the instance: a directory of numbered scripts (NN_name.sh), each with a header that says what the step changes. Until -apply it prints the plan and runs nothing. With -apply the steps run in order and the run stops at the first failure, naming the step to resume from with -from. -confirm permits the steps that change the database or the indices. NAME=value words are parameters for the steps (capitals and underscores in the name). With -json each step leaves one JSON line on standard output.

clasm rdm-migration run-recipe is the same runner for an EC2 instance.

Options go before the arguments: an option written after an argument is a usage error and nothing runs.

# OPTIONS

-text, -json
: Print plain text (the default) or JSON. With -json an error is a JSON object on standard error.

-apply
: Run the steps. Without it the plan is printed and nothing runs.

-from STEP
: Resume at this step, after a failure.

-confirm
: Do what the dry run only describes. Without it nothing changes.

# EXIT STATUS

0 on success; 1 when the answer is no; 2 for a usage error; 69 when Multipass or S3 cannot be reached. The whole list is in clmpm-exit-codes(7).

# EXAMPLES

    clmpm run-recipe rehearse upgrade/v13-to-v14.1 SNAP=before-upgrade
    clmpm run-recipe -apply -confirm rehearse upgrade/v13-to-v14.1 SNAP=before-upgrade
    clmpm run-recipe -apply -confirm -from load rehearse upgrade/v13-to-v14.1 SNAP=before-upgrade

# SEE ALSO

clmpm(1), clmpm-exit-codes(7)
