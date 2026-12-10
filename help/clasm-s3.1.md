%clasm-s3(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-s3 -- S3 buckets, static website hosting and backup archives

# SYNOPSIS

clasm s3

clasm s3 show-buckets [-text|-json|-jsonl]

clasm s3 restrict-website-access show [-text|-json] BUCKET

clasm s3 restrict-website-access add [--label TEXT] [--confirm BUCKET] [--relax-public-access-block] BUCKET CIDR|campus

clasm s3 restrict-website-access remove [--confirm BUCKET] BUCKET CIDR|campus

clasm s3 restrict-website-access private [--confirm BUCKET] BUCKET

# DESCRIPTION

The S3 domain lists and manages buckets. Its menu is Show Buckets, Create Bucket,
Configure Static Website Hosting, Restrict Website Access, Browse and Manage Objects,
Manage Bucket Lifecycle Policies and Delete Bucket. Show Buckets and Restrict Website Access have command-line forms.

Create Bucket
: Prompts for a name (checked against S3's naming rules before AWS is called), a
  region and a purpose: website, backup or internal. All four Public Access Block
  settings are turned on, so a bucket is never public by omission, and the bucket
  is tagged with its purpose.

Configure Static Website Hosting
: Prompts for the index and error documents (index.html and error.html by
  default). The bucket stays private; fronting it publicly is CloudFront's job.

Restrict Website Access
: Limits who can read a test website bucket (over its S3 website address, plain
  HTTP) to a list of source CIDRs: a bucket policy allowing s3:GetObject only
  from them. Actions: show the access, restrict to campus (131.215.0.0/16), add a
  CIDR (a person's /32, with a label that becomes the statement's Sid), remove a
  CIDR, and return to private. Every change shows the plan and asks first, and
  saves the bucket's old policy and Public Access Block under
  ~/.clasm_preimages/ before writing. Return to private removes the restriction
  statements (other statements stay) and turns all four Block Public Access
  settings back on. If S3 rejects the policy as public, clasm offers to turn off
  BlockPublicPolicy and RestrictPublicBuckets for that bucket only. Buckets tagged
  Environment production or staged are refused: they go through CloudFront.
  Command line: restrict-website-access, below.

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
: List the buckets with region, static website state, website access and purpose.
  Website access is read only for static-website buckets: "restricted (N)" for a
  source-CIDR policy written by Restrict Website Access (the CIDRs are in -json as
  access_cidrs), "no policy", "other" for a policy clasm did not write, "unknown"
  when it could not be read, and "-" for a bucket that is not a website. When a
  policy has statements clasm did not write, S3 is also asked whether it counts the
  policy as public and the answer is added: "other, public", "other, not public",
  "restricted (N) +other, public" (-json: policy_is_public, null when S3 was not
  asked or could not say). "No policy"
  is not "private": Block Public Access and ACLs are a separate matter. With no
  option it opens the interactive view.

restrict-website-access VERB ...
: The command-line form of Restrict Website Access. The verbs are show (print the
  bucket's access), add (allow one more CIDR; the word campus means 131.215.0.0/16,
  and any other CIDR needs --label), remove (drop one CIDR; the last one returns
  the bucket to private) and private (remove the restriction and turn all four
  Block Public Access settings on). Add, remove and private are a dry run until
  --confirm BUCKET: with no terminal the plan is printed and nothing changes
  (exit 0), and a terminal is asked to type the bucket name. A CIDR already in the
  list, or absent on remove, is left alone, so a script can repeat a command.

# OPTIONS

-text, -json, -jsonl
: The output format (clasm-cli(7)).

# EXIT STATUS

See clasm-exit-codes(7).

# EXAMPLES

    clasm s3 show-buckets -json | jq -r '.[].name'

    clasm s3 restrict-website-access show my-test-bucket

    clasm s3 restrict-website-access add --confirm my-test-bucket my-test-bucket campus

    clasm s3 restrict-website-access add --label tk-home my-test-bucket 203.0.113.7/32

    clasm s3 restrict-website-access private --confirm my-test-bucket my-test-bucket

# SEE ALSO

clasm(1), clasm-cli(7), clasm-exit-codes(7), clasm-rdm-backup-and-restore(1)
