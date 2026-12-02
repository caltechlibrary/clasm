%clasm-exit-codes(7) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-exit-codes -- the exit status of every clasm command line

# DESCRIPTION

The command-line forms of clasm (`clasm DOMAIN ACTION ARGUMENTS`, clasm-cli(7)) end
with one of these exit codes, the ones the other tools of the Digital Library
Development group use (workspace DR-0014). A script can tell "the answer is no" from
"something is broken" from "try again later" by the code alone. The interactive
session has no exit code of its own beyond 0, 1 for a failed start, and 78.

# EXIT STATUS

0
: Success. A dry run that printed its plan and changed nothing is also 0.

1
: The action itself failed, or the answer is no: a gate or a check refused, such as
  deleting an instance profile that still holds a role.

2
: A usage error: an unrecognized domain or action, the wrong number of arguments, an
  unknown option, or a --confirm that does not name the target. Nothing ran. An
  unknown help topic is also 2.

65
: Content that was read is wrong, such as a bad recipe or output clasm could not read
  from an instance.

66
: A named input is missing, such as a recipe directory or an instance with no app.

69
: AWS, the instance or its service cannot be reached. This includes a network error
  while a form loads its data at startup, after two retries.

70
: An internal error, or a step that exited with a code outside this table.

75
: Trying again later may succeed.

78
: ~/.clasm is wrong, or was written by a newer version of clasm.

# EXAMPLES

    clasm compute stop-ec2-instance --confirm box box
    case $? in
      0)  echo stopped ;;
      69) echo "AWS unreachable; retry" ;;
      *)  echo failed >&2 ;;
    esac

# SEE ALSO

clasm(1), clasm-cli(7), clmpm-exit-codes(7)
