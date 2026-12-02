%clmpm-exit-codes(7) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clmpm-exit-codes -- the exit status of every clmpm command

# DESCRIPTION

Every clmpm command ends with one of these exit codes, the same ones the other
tools of the Digital Library Development group use (workspace DR-0014). A script
can tell "the answer is no" from "something is broken" from "try again later" by
the code alone. With -json an error is also a JSON object on standard error that
carries the code, a class name and the message.

# EXIT STATUS

0
: Success. A dry run that said what it would do also exits 0.

1
: The answer is no. There is no such instance, a pre-flight check or a gate
  refused, or the instance's state forbids the action (for example, cloning an
  instance that is running). Class "negative".

2
: A usage error. An unknown verb, a wrong number of arguments, an unknown option,
  or an option written after an argument. Nothing ran. Class "usage".

65
: Content that was read is wrong. A download failed verification, or a recipe
  is malformed. Class "data".

66
: A file or directory that was named does not exist, such as the cloud-init
  file or the recipe directory. Class "no_input".

69
: Something clmpm needs cannot be reached: Multipass, S3, or the instance's
  services. Class "unavailable".

70
: An internal error: a bug, or an error nothing classified. Class "internal".

75
: A wait timed out. Trying again later may succeed. Class "temp_fail".

78
: The configuration file ~/.clasm is wrong, or was written by a newer version.
  Class "config".

# EXAMPLES

Branch on the code in a script.

    clmpm wait-for-cloud-init -wait 30m rehearse
    case $? in
      0)  echo "ready" ;;
      75) echo "still setting itself up; try again" ;;
      *)  echo "failed" >&2; exit 1 ;;
    esac

# SEE ALSO

clmpm(1)
