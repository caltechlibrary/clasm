%clasm-s3(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-s3 -- S3 buckets, static website hosting and backup archives

# SYNOPSIS

clasm s3

clasm s3 show-buckets [-text|-json|-jsonl]

# DESCRIPTION

The S3 domain lists and manages buckets. Its menu is Show Buckets, Create Bucket,
Configure Static Website Hosting, Browse and Manage Objects, Manage Bucket
Lifecycle Policies and Delete Bucket. Only the listing has a command-line form.

Create Bucket
: Prompts for a name (checked against S3's naming rules before AWS is called), a
  region and a purpose: website, backup or internal. All four Public Access Block
  settings are turned on, so a bucket is never public by omission, and the bucket
  is tagged with its purpose.

Configure Static Website Hosting
: Prompts for the index and error documents (index.html and error.html by
  default). The bucket stays private; fronting it publicly is CloudFront's job.

Browse and Manage Objects
: The interactive file manager: upload, download, delete, edit metadata, filter,
  find, sync a linked local directory, and tag objects.

Manage Bucket Lifecycle Policies
: Shows a bucket's rules and adds, edits or removes one. Buckets tagged Purpose:
  backup get a guided flow (expire after days, transition after days); others get
  a generic editor. AWS applies lifecycle rules on its own schedule, typically in
  24 to 48 hours.

Delete Bucket
: The bucket must be empty, and the exact name is typed to confirm.

# COMMANDS

show-buckets [-text|-json|-jsonl]
: List the buckets with region, static website state and purpose. With no option
  it opens the interactive view.

# OPTIONS

-text, -json, -jsonl
: The output format (clasm-cli(7)).

# EXIT STATUS

See clasm-exit-codes(7).

# EXAMPLES

    clasm s3 show-buckets -json | jq -r '.[].name'

# SEE ALSO

clasm(1), clasm-cli(7), clasm-exit-codes(7), clasm-rdm-backup-and-restore(1)
