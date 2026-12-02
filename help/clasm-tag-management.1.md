%clasm-tag-management(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-tag-management -- tags on every kind of resource clasm knows

# SYNOPSIS

clasm tag-management

clasm tag-management show-all-tags [-text|-json|-jsonl] KIND

clasm tag-management tag-resource [-text|-json] [--replace] KIND NAME-OR-ID --tag KEY=VALUE [--tag KEY=VALUE]...

clasm tag-management show-untagged [-text|-json|-jsonl] [KIND...]

# DESCRIPTION

The Tag Management domain is the general tag editor. Its menu is Show all tags,
Manage tags and Show untagged resources. Each starts by picking a resource kind:
instance, ami, launch-template, key-pair, s3-bucket, iam-role,
iam-instance-profile, iam-policy, ebs-volume, ebs-snapshot or network-interface.
Volumes, snapshots and network interfaces have no name of their own, so each is
listed by its ID with what identifies it. Snapshots are only the ones the account
owns, and network interfaces an AWS service manages for you are left out.

Show all tags
: Every resource of the kind with its full tag map.

Manage tags
: Add, update or remove one tag on one resource. Editing the Origin tag here is
  how a resource is marked DLD-owned.

Show untagged resources
: What has no tags, to find what to tag.

# COMMANDS

show-all-tags KIND
: List every resource of KIND with its tags.

tag-resource KIND NAME-OR-ID --tag KEY=VALUE
: Add each tag. A missing tag is added, a tag with the same value is left alone and
  counts as done, and a tag with a different value is refused (exit 1, nothing
  changed) unless --replace is given. Options may come before or after the kind and
  the name, and --tag may be repeated.

show-untagged [KIND...]
: List the resources with no tags, of the kinds named or of all kinds.

# OPTIONS

--tag KEY=VALUE
: A tag to add. The first = splits the key from the value; the value may be empty.

--replace
: Also change a tag that already has a different value.

-text, -json, -jsonl
: The output format (clasm-cli(7)).

# EXIT STATUS

See clasm-exit-codes(7).

# EXAMPLES

    clasm tag-management show-all-tags instance
    clasm tag-management tag-resource instance caltechauthors-v13 --tag Environment=production
    clasm tag-management show-untagged ebs-volume ebs-snapshot

# SEE ALSO

clasm(1), clasm-cli(7), clasm-exit-codes(7), clasm-iam(1)
