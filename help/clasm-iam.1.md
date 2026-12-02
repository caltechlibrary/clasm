%clasm-iam(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-iam -- IAM roles, instance profiles and policies

# SYNOPSIS

clasm iam

clasm iam ACTION [OPTIONS] [ARGUMENTS]

# DESCRIPTION

The IAM domain manages roles, instance profiles and policies. It never creates,
changes or deletes IAM users. The menu is grouped List, Detail, Create,
Attach/Detach and Delete: Show Roles, Show Instance Profiles, Show Policies, Show
Role Detail, Show Instance Profile Detail, Create Role from Template, Create
Instance Profile, Attach Policy to Role, Detach Policy from Role, Remove Role from
Instance Profile, Delete Instance Profile and Delete Role.

Every row shows the literal value of its Origin tag, or "(unset)". Anything not
recognized as DLD-owned through that tag is read-only for anything that would
change its permissions; tagging it is always allowed. Which tag key and value mean
DLD-owned is set in Configuration (clasm-configuration(1)).

Create Role from Template
: Six curated, parametrized templates: Static Website, RDM Repository Instance,
  Bridge Service, Patron-Facing Service, Data Processing, and RDM Restore Source
  (read-only). You give plain resource names or IDs and clasm builds the ARNs.
  RDM Restore Source is for a test instance that restores from production's
  backups: SSM plus ListBucket and GetObject on one or two backup buckets, and an
  explicit Deny of every write and delete on them. This is the only action that
  creates new permissions, and it is template-only by design.

Create Instance Profile
: Wraps a role in an instance profile, named after the role by default and tagged
  DLD-owned. A name already in use is refused, and another asked for, before you
  are asked to confirm.

Delete Instance Profile
: Checks the profile first. If a role is still in it, clasm refuses before asking
  anything and names the role to remove first. Otherwise a yes/no confirmation.

Delete Role
: Needs the exact name typed, and cascades to the role's own dedicated policy when
  it was created by a template and is not used elsewhere. The most destructive
  action in the menu, so it is last.

# COMMANDS

show-roles, show-instance-profiles, show-policies [-text|-json|-jsonl]
: List them with their Origin tag.

show-role-detail [-text|-json] ROLE
: The trust policy, attached and inline policies, tags, whether the role is
  SSM-capable, and which instance profiles hold it.

show-instance-profile-detail [-text|-json] PROFILE
: The profile's roles and tags and whether it is SSM-capable.

create-role-from-template [-text|-json] [--PARAMETER VALUE...] TEMPLATE ROLE
: Create a role from a template, each prompt an option. `--help` lists the
  templates and their parameters.

create-instance-profile [-text|-json] PROFILE ROLE
: Create an instance profile around a role. A name already in use is an error here,
  which is what a script wants.

remove-role-from-instance-profile [--confirm PROFILE] ROLE PROFILE
: Take a role out of an instance profile.

delete-instance-profile [--confirm PROFILE] PROFILE
: Delete a DLD-owned profile. Refused, naming the role, while one is in it.

delete-role [--confirm ROLE] ROLE
: Delete a DLD-owned role.

# OPTIONS

--confirm NAME
: Run without prompting. The value must equal the target's name exactly. Without
  it a terminal is asked to confirm; with no terminal the plan is printed, nothing
  is changed and the exit status is 0.

-text, -json, -jsonl
: The output format (clasm-cli(7)).

# EXIT STATUS

See clasm-exit-codes(7).

# EXAMPLES

    clasm iam show-roles -json
    clasm iam create-instance-profile rdm-test-profile rdm-test-role
    clasm iam delete-instance-profile --confirm rdm-test-profile rdm-test-profile

# SEE ALSO

clasm(1), clasm-cli(7), clasm-exit-codes(7), clasm-configuration(1)
