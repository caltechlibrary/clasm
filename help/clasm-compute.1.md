%clasm-compute(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-compute -- EC2 instances, AMIs and launch templates

# SYNOPSIS

clasm compute

clasm compute ACTION

clasm compute ACTION [OPTIONS] [ARGUMENTS]

# DESCRIPTION

The Compute domain works on EC2 instances, the AMIs the account owns and launch
templates, across the regions in ~/.clasm. Pick it from the domain picker for its
menu, or name it on the command line. `clasm compute` opens the menu,
`clasm compute ACTION` opens one action's prompts, and `clasm compute ACTION`
followed by its arguments runs the action without prompts (see clasm-cli(7)).

The menu is grouped View and inspect, Instance, AMI, then Launch template. Every
menu item prompts for what it needs, validates it, and asks for explicit
confirmation before a destructive or billable action: terminating an instance or
removing an AMI needs the exact ID or Name tag typed. After a successful action
the listing is refreshed.

Show instances, Show instance detail, Show AMIs, Show AMI detail, Show launch
templates, Show launch template detail
: Listings and curated detail for one resource: type, security groups, subnet, IAM
  instance profile, EBS volumes and tags.

Show/export cloud-init for an instance or AMI
: Print the cloud-init user data, or write it to a file. For an AMI it launches a
  temporary billable instance in the security group set in Configuration.

Create EC2 instance from AMI, from cloud-init YAML, from launch template
: The three ways to launch. IMDSv2 and SSM are always required.

Start, Stop, Terminate EC2 instance
: Power state. Terminate needs the exact instance ID or Name tag typed.

Resize instance's root volume
: Grows a running instance's EBS root volume and grows the partition and
  filesystem over SSM, falling back to printed manual instructions if the disk
  layout is not recognized.

Associate/replace IAM instance profile
: Attach or swap an instance profile on a running instance.

Manage tags for an instance or AMI
: Add, update or remove one tag; Tag Management has the general editor.

Create AMI from EC2 instance, Remove AMI
: Make an AMI from a running or stopped instance; remove one.

Create launch template from cloud-init YAML, Sync cloud-init YAML to a launch template, Modify launch template's instance type / EBS root volume size, Promote a launch template version to default, Delete launch template version(s), Delete a launch template
: Launch template maintenance. Sync and Modify create a new version only; Promote
  makes a version the default. Modify asks for a replacement AMI if the new
  instance type's architecture does not match.

# COMMANDS

The actions that run without prompts when given their arguments. `--help` after
an action prints its usage and options.

show-instances [-text|-json|-jsonl]
: List the instances. With no option it opens the interactive view.

show-instance-detail [-text|-json] INSTANCE
: One instance, by Name tag or ID.

show-amis [-text|-json|-jsonl]
: List the AMIs the account owns.

show-ami-detail [-text|-json] AMI
: One AMI, by name or ID.

show-launch-templates [-text|-json|-jsonl]
: List the launch templates.

show-launch-template-detail [-text|-json] [-versions] TEMPLATE [VERSION]
: One template version, or with -versions every version.

show-export-cloud-init-for-an-instance-or-ami [-text|-json] [-launch-temporary-instance [-security-group SG]] INSTANCE-OR-AMI [FILE]
: The cloud-init of an instance or AMI, to standard output or FILE. An AMI needs
  -launch-temporary-instance.

create-ec2-instance-from-launch-template [-text|-json] TEMPLATE [VERSION]
: Launch an instance from a template version.

start-ec2-instance [-text|-json] [-no-wait] INSTANCE
: Start an instance and wait until it is running, unless -no-wait.

stop-ec2-instance [-text|-json] [-no-wait] [--confirm INSTANCE] INSTANCE
: Stop an instance. Without --confirm a terminal is asked; with no terminal the
  plan is printed and nothing changes.

associate-replace-iam-instance-profile [-text|-json] INSTANCE PROFILE
: Attach or replace the instance's profile.

create-launch-template-from-cloud-init-yaml [-text|-json] --name TEMPLATE --ami AMI --instance-type TYPE --key-pair NAME --security-group SG[,SG...] --subnet SUBNET --iam-instance-profile NAME --name-tag NAME --environment ENV [--project TAG] [--root-volume-gb N] CLOUD-INIT-FILE
: Create version 1 of a launch template, with each prompt an option.

# OPTIONS

-text, -json, -jsonl
: The output format of a listing or detail form (clasm-cli(7)).

# EXIT STATUS

See clasm-exit-codes(7). An unreachable AWS is 69.

# EXAMPLES

    clasm compute show-instances -json | jq -r '.[] | select(.state=="stopped") | .name'
    clasm compute show-instance-detail -json caltechauthors-v13 | jq .total_ebs_gib
    clasm compute show-export-cloud-init-for-an-instance-or-ami caltechauthors-v13 > cloud-init.yaml
    clasm compute stop-ec2-instance --confirm caltechauthors-test-v13 caltechauthors-test-v13

# SEE ALSO

clasm(1), clasm-cli(7), clasm-exit-codes(7), clasm-tag-management(1)
