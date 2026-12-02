/**
 * helptext.go holds the help documentation for the clasm command.
 */
package clasm

const (
	ClasmHelpText = `%{app_name}(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

{app_name}

# SYNOPSIS

{app_name} [OPTIONS]

{app_name} DOMAIN [ACTION [ARGUMENTS...]]

{app_name} help [TOPIC]

{app_name} version

{app_name} license

# DESCRIPTION

{app_name} is an interactive command line tool for administering AWS EC2
instances, AMIs, and S3 backup archives for Caltech Library DLD's
infrastructure, across the regions configured in ~/.clasm (default:
us-west-1, us-west-2). Its primary use case today is managing instances
behind this team's Invenio RDM deployments, but nothing in its
mechanisms (tagging, backup archival, cloud-init inspection) is
RDM-specific.

Run with no options to launch the interactive tool: after authenticating,
it presents a domain picker -- Compute (EC2 instances, AMIs, and launch
templates), Key Management (SSH key pairs), S3 (buckets, static website
hosting, and backup archival), Tag Management (add/update/remove/
list tags across any of the above from one place), IAM (roles, instance
profiles and policies), RDM Backup & Restore (Invenio RDM's SQL and
OpenSearch backup, restore and index-health lifecycle), RDM Migration
(running an upgrade recipe on an instance, command line only for now) and
Configuration. Each domain has its
own menu of operations (e.g. Compute: create/start/stop/terminate an
instance, create/remove an AMI, create/sync/promote/delete a launch
template, show/export cloud-init) reachable after picking that domain;
resource listings are shown on request via each domain's own "Show..."
choice, not dumped automatically at startup.

An instance's Environment tag is one of production, staged, development
or test. Production and staged instances are protected: destructive
actions, and recipe steps that change the database or indices, need
--confirm. Multipass virtual machines for rehearsals are managed by the
companion program clmpm (see clmpm(1)), which shares ~/.clasm.

Some menu actions can also be run directly from the command line, once
trusted enough for unattended use (e.g. via cron), bypassing every
prompt: {app_name} \<domain\> \<action\> \<args...\>. See user_manual.md,
"Non-interactive (CLI) Usage" for the full syntax and which actions
currently support it.

# OPTIONS

-config
: path to clasm' own YAML config file (regions, etc.); defaults to
~/.clasm. A directory at that path (an older installer left an empty one)
is treated as no config file, with a warning. AWS credentials and profile selection are never read from
here -- they remain the AWS SDK's responsibility via its standard
chain (~/.aws/credentials, ~/.aws/config, environment variables, SSO)

-debug
: write a JSONL debug log of every AWS SDK call to
./clasm-debug-\<timestamp\>.jsonl in the current directory

-help [TOPIC]
: display help, or the page of one topic: a domain (for example
  {app_name} -help iam) or a concept. The words help,
  version and license are reserved and mean -help, -version and -license:
  {app_name} help iam is the same as {app_name} -help iam. An unknown topic
  is a usage error that lists the valid ones

-license
: display license

-version
: display version

# EXAMPLES

~~~
   {app_name}
~~~

`
)
