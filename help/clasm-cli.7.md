%clasm-cli(7) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-cli -- running clasm without the menus, for scripts and cron

# SYNOPSIS

clasm DOMAIN

clasm DOMAIN ACTION

clasm DOMAIN ACTION [OPTIONS] ARGUMENTS...

clasm help [TOPIC] | version | license

# DESCRIPTION

Beyond its flags, clasm takes a path through its menus on the command line, so an
action you trust can be scripted or put in a crontab.

`clasm`
: The domain picker.

`clasm DOMAIN`
: Jump into that domain's menu, as if picked from the picker. Backing out with q
  returns to the picker.

`clasm DOMAIN ACTION`
: Jump into that one action's interactive prompts.

`clasm DOMAIN ACTION ARGUMENTS...`
: Run the action non-interactively: no prompts, no clearing of the screen, and a real
  exit status (clasm-exit-codes(7)). A mistyped invocation fails at once with a clear
  message rather than waiting for a terminal that is not there.

This is experimental. Domain and action names, the order and meaning of arguments,
and the output formats may change before 1.0; check the release notes on upgrade.

Names. A domain is compute, key-management, s3, tag-management, iam,
rdm-backup-and-restore, rdm-migration or configuration. An action's name is made from
its menu label by a fixed rule: lowercase, & becomes and, parenthetical asides and a
possessive 's are dropped, and every other run of punctuation and spaces becomes one
hyphen ("Resize instance's root volume" is resize-instance-root-volume). An action is
valid only under its own domain. The words help, version and license are reserved: no
domain or action may take one.

Output formats. Every read-only form takes -text (the default, the screen layout
without colour, for people), -json (one document with complete values and full tags;
an empty listing is []) or -jsonl (listings only, one compact object per line).
Giving more than one is a usage error. JSON keys are snake_case; unknown values are
empty strings. A listing with no required argument opens the interactive view unless
an option is given, and -text asks for the default explicitly.

Options go before the arguments: a word after an argument is an argument. `--help`
after any action prints its usage and options and exits 0.

Destructive forms are a dry run unless confirmed. With --confirm TARGET the action
runs without a prompt, and TARGET must equal the target's ID or name exactly,
otherwise it is a usage error before any AWS call. Without --confirm a terminal is
asked to type the target; with no terminal the plan is printed, "Nothing was
changed" is said, and the exit status is 0 without waiting for input.

An unreachable AWS at startup is exit 69 for every form. A bucket that does not
answer is tried twice more before that.

Help. `clasm help` is `clasm -help`, `clasm version` is `clasm -version` and `clasm
license` is `clasm -license`. `clasm help TOPIC` prints a topic page, such as `clasm
help iam`, the page of one domain, or `clasm help exit-codes`. An unknown topic is a
usage error that lists the valid ones.

# OPTIONS

-config FILE
: Use this config file instead of ~/.clasm (clasm-configuration(1)).

-debug
: Write a JSONL log of every AWS SDK call to ./clasm-debug-TIMESTAMP.jsonl.

-help, -license, -version
: The informational flags; each has a word form (see above).

# EXAMPLES

    clasm compute show-instances -json | jq -r '.[] | select(.state=="stopped") | .name'
    clasm iam delete-role --confirm old-role old-role
    clasm help rdm-backup-and-restore

# SEE ALSO

clasm(1), clasm-exit-codes(7), clasm-compute(1), clasm-rdm-backup-and-restore(1)
