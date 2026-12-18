
# User Manual

`clasm` is an interactive command-line tool for administering AWS EC2
instances, AMIs, launch templates, key pairs, S3 buckets/static websites,
IAM roles/profiles/policies, and Invenio RDM backup/restore for Caltech
Library DLD's infrastructure, across the regions configured in `~/.clasm`
(default: us-west-1, us-west-2).

> `DESIGN.md`, `PLAN.md` and the decision records referenced below are no
> longer kept in this repository. They live in the DLD workspace under
> `agents/projects/clasm/`.

## Starting clasm

Run with no arguments:

~~~shell
clasm
~~~

clasm authenticates using the AWS SDK's default credential chain and
prints `clasm <version> -- authenticated as AWS account <account-id>`
before showing the domain picker. If credentials aren't resolvable, it
fails fast with a clear message rather than a raw SDK error.

## Domain Picker

On startup you choose a domain to work in:

- **Compute** (EC2 & AMI) -- instances, AMIs, and launch templates; see
  below
- **Key Management** -- EC2 key pairs; see below
- **S3** (Buckets & Static Websites) -- see below
- **Tag Management** -- add/update/remove/list tags across every taggable
  resource kind (instances, AMIs, launch templates, key pairs, S3
  buckets, IAM roles/instance profiles/policies, EBS volumes and
  snapshots, network interfaces) from one place; see below
- **IAM** -- browse and manage IAM roles, instance profiles, and
  policies; see below
- **RDM Backup & Restore** -- generate and archive Invenio RDM Postgres
  dumps and OpenSearch snapshots, and restore either from S3; see below
- **Configuration** -- view or edit clasm's own `~/.clasm` settings; see
  below
- **CloudFront** -- designed (see `DESIGN.md`, `PLAN.md`
  Phase 21) but not on the active roadmap and not exposed in the domain
  picker

## Compute Menu

Choosing Compute lists the account's current EC2 instances and owned
AMIs (aggregated across both configured regions, with Public/Private IP
columns and color-coded state), then presents, grouped View/Inspect ->
Instance -> AMI -> Launch Template:

 1. Show instances
 2. Show instance detail
 3. Show AMIs
 4. Show AMI detail
 5. Show launch templates
 6. Show launch template detail
 7. Show/export cloud-init for an instance or AMI
 8. Create EC2 instance from AMI
 9. Create EC2 instance from cloud-init YAML
10. Create EC2 instance from launch template
11. Start EC2 instance
12. Stop EC2 instance
13. Terminate EC2 instance
14. Resize instance's root volume
15. Associate/replace IAM instance profile
16. Manage tags for an instance or AMI
17. Create AMI from EC2 instance (running or stopped)
18. Remove AMI
19. Create launch template from cloud-init YAML
20. Sync cloud-init YAML to a launch template
21. Modify launch template's instance type / EBS root volume size
22. Promote a launch template version to default
23. Delete launch template version(s)
24. Delete a launch template

Every item is interactive: clasm prompts for each required value in
turn, validates input, and asks for explicit confirmation before any
destructive or billable action (instance termination and AMI removal
require typing the exact instance/AMI ID or Name tag to confirm). Every
successful operation automatically refreshes the resource listing
afterward.

A few items worth calling out beyond the original single-instance/AMI
core: **Show instance detail**/**Show AMI detail** show one resource's
full curated fields (instance type, security groups, subnet, IAM
instance profile, EBS volume sizes, tags, and -- for AMIs -- block
device mappings), distinct from the list views above them. **Resize
instance's root volume** grows a running instance's EBS root volume and
automates the OS-level partition/filesystem growth via SSM, falling back
to printed manual instructions if that automation can't proceed safely
(e.g. an unrecognized disk layout). **Associate/replace IAM instance
profile** attaches or swaps an instance profile on an already-running
instance -- the launch-time equivalent lives in the Create EC2 instance
flows. **Launch templates** (items 5, 6, 19-24) are built directly from
cloud-init YAML rather than from an existing instance, support version
history/diffing, and enforce the same IMDSv2/SSM requirements as regular
launches. **Modify launch template's instance type / EBS root volume
size** creates a new version of a template with a different instance
type and/or a larger root volume, inheriting everything else (including
cloud-init user data) from the source version you pick -- and if the new
instance type's architecture doesn't match the template's current AMI
(x86_64 vs arm64), it prompts you to pick a replacement AMI, filtered to
that architecture in the template's own region. That is the action to
reach for when an instance launched from a template fails on an
AMI-architecture/instance-type mismatch. Like **Sync cloud-init YAML to
a launch template**, it only creates the new version; use **Promote a
launch template version to default** to make it the one new launches
use. See `DESIGN.md`, "Core Features" for the full prompt
sequence and behavior of each item.

## Key Management Menu

Choosing Key Management lists the account's current EC2 key pairs
(aggregated across both configured regions), then presents:

1. Show Key Pairs
2. Create Key Pair
3. Import Key Pair
4. Delete Key Pair

**Create Key Pair** picks a region, generates a new ED25519 key pair via
AWS, and saves the private key to `~/.ssh/<name>.pem` at mode `0600` --
the same underlying primitive Compute's "Create EC2 instance from AMI"
uses for its inline "type `new`" key-pair shortcut. **Import Key Pair**
registers an existing public key (a local `.pub` file -- not a private
key/`.pem` file; if you only have a private key, derive its public half
with `ssh-keygen -y -f <private-key> > file.pub`) with AWS instead of
generating a new one; clasm validates the file looks like a well-formed
SSH public key before calling AWS. **Delete Key Pair** warns
about any instances that were launched with the key pair being deleted
(they keep running; the key pair just can't be used for new launches
afterward) and requires typing the exact key pair name to confirm. See
`DESIGN.md`, "Key Management Domain" for the full prompt
sequence.

## S3 Menu

Choosing S3 lists the account's current buckets (Name, Region, Static
Website, Website Access, Purpose), then presents:

1. Show Buckets
2. Create Bucket
3. Configure Static Website Hosting
4. Restrict Website Access
5. Browse & Manage Objects
6. Manage Bucket Lifecycle Policies
7. Delete Bucket

The **Website Access** column says whether a bucket's policy limits who
can read it: `no policy`, `restricted (N)` for a source-address
restriction of N statements (see Restrict Website Access below), or
`other policy` with S3's own verdict on whether it is public. From a
script, `clasm s3 show-buckets -text` (or `-json`) prints the same
list.

**Create Bucket** asks for a **kind**, a name (validated locally
against S3's naming rules before ever calling AWS), a region and an
environment. The kinds are **private** (backups and internal data;
purpose internal or backup), **website-campus** (a website readable only
from the campus network), **website-public** (a website readable by
anyone with no CloudFront; it needs the bucket name typed to confirm and
says plainly that the bucket becomes world-readable) and
**website-cloudfront** (a private bucket with a policy that lets one
CloudFront distribution read it; the distribution ID may be left blank
until the distribution exists, and running Create Bucket again with it
adds the policy). Every kind turns all four Public Access Block settings
on first (a public website turns off only the two policy settings, at the
end) and tags the bucket Purpose, Environment and Origin. A bucket that
already exists is not changed, except that a missing policy is added.
The command-line form is `clasm s3 create-bucket [options] KIND BUCKET`.
**Configure Static Website Hosting** picks a bucket and prompts index/
error documents (defaulting to `index.html`/`error.html`); the bucket
stays private -- fronting it publicly is CloudFront's job once that
domain exists. **Restrict Website Access** limits who can read a test
website bucket, over its S3 website address, to a list of source
addresses: a bucket policy that allows reading only from them. It can
show the current access, restrict the bucket to the campus network
(131.215.0.0/16), add or remove one address (a person's /32, with a
label), and return the bucket to private. Every change shows its plan
and asks first, and saves the bucket's old policy and Public Access
Block settings under `~/.clasm_preimages/` before writing. Buckets
tagged Environment `production` or `staged` are refused. The
command-line form is `clasm s3 restrict-website-access`. **Browse & Manage Objects** picks a bucket (optionally
linking a local directory for a two-pane view) and opens the interactive
file manager: upload, download, delete, view/edit metadata, filter,
find, sync a linked local directory, and tag one or more objects, all
from one screen. This is also where the former separate "Sync Local
Directory to Bucket" and standalone bulk-delete actions live now.
**Manage Bucket Lifecycle Policies** picks a bucket and shows its
current rules, then lets you view a rule's full detail, or add, edit, or
remove one: buckets tagged `Purpose: backup` get a guided flow (expire-
after-days, transition-after-days with a curated storage-class choice);
everything else gets a generic editor (named rules, arbitrary
transitions from the full storage-class list, optional expiration).
Every add/edit/remove is confirmed with a reminder that AWS evaluates
lifecycle rules on its own schedule (typically 24-48 hours), not
immediately. **Delete Bucket** requires the bucket to be empty first and
typing the exact bucket name to confirm. See `DESIGN.md`, "S3
Domain (Buckets & Static Websites)" for the full prompt sequence.

## Tag Management Menu

Choosing Tag Management presents:

1. Show all tags
2. Manage tags
3. Show untagged resources

Both start by picking a resource **kind** -- Instance, AMI, Launch
Template, Key Pair, S3 Bucket, IAM Role, IAM Instance Profile, IAM
Policy, EBS Volume, EBS Snapshot, or Network Interface (the last three
added by DR-0192: they have no name of their own, so each is listed by
its ID with what identifies it -- size and attachment, description,
private IP -- and is read fresh from your regions every time; snapshots
are only the ones your account owns, and network interfaces an AWS
service manages for you, a load balancer's for example, are left out).
**Show all tags** then lists every resource of that kind with
its full tag map, for a quick "what's tagged and what isn't" scan.
**Manage tags** picks one specific resource of that kind and lets you
add, update, or remove a single tag key/value pair. This is the
general-purpose tag editor across every taggable resource kind in
clasm -- distinct from Compute's own narrower "Manage tags for an
instance or AMI," which is scoped to just those two kinds and reachable
without leaving the Compute domain. Editing the `Origin` tag (see IAM,
below) through this same flow is how a resource gets marked DLD-owned --
there's no separate, dedicated action for it. From a script, `tag-resource`
is the same editor's command-line form. See
`DESIGN.md`, "Tag Management Domain."

## IAM Menu

Choosing IAM presents, grouped List -> Detail -> Create ->
Attach/Detach -> Delete:

1. Show Roles
2. Show Instance Profiles
3. Show Policies
4. Show Role Detail
5. Show Instance Profile Detail
6. Create Role from Template
7. Create Instance Profile
8. Attach Policy to Role
9. Detach Policy from Role
10. Remove Role from Instance Profile
11. Delete Instance Profile
12. Delete Role

Every role/instance profile/policy row shows its `Origin` tag's literal
value, or "(unset)" if never set -- a config-driven convention (see
Configuration, below), not a hardcoded vocabulary. Roles, instance
profiles, and policies not recognized as DLD-owned (via that `Origin`
tag) are read-only for anything that would change their permissions;
tagging them is still always allowed, so a support contact can be
recorded. **Show Role Detail**/**Show Instance Profile Detail** show
trust policy, attached/inline policies (with on-demand document
viewing), tags, whether the role/profile is SSM-capable, and (for roles)
which instance profiles reference it. **Create Role from Template**
offers six curated, parametrized templates (Static Website, RDM
Repository Instance, Bridge Service, Patron-Facing Service, Data
Processing, RDM Restore Source (read-only)) -- you supply plain
resource names/IDs and clasm constructs the ARNs. **RDM Restore Source
(read-only)** is the role for a test instance that restores from
production's backups: SSM plus `ListBucket`/`GetObject` on one or two
backup buckets (optionally only under one key prefix, the source
instance's name), and an explicit `Deny` of every write and delete on
those buckets, so a policy attached later cannot reopen them (DR-0184).
This is the only IAM action that creates new permissions from
scratch, and it's deliberately template-only, not free-form policy
authoring. **Create Instance Profile** wraps a role in an instance
profile (named after the role by default, tagged DLD-owned) so it can be put
on an instance; a name already in use is refused, and another asked for,
before you are asked to confirm. **Attach/Detach Policy to/from Role**, **Remove Role from
Instance Profile**, **Delete Instance Profile**, and **Delete Role** are
all scoped to DLD-owned roles and instance profiles only. **Remove Role
from Instance Profile** picks a role, then which of the instance
profiles it currently belongs to should drop it -- the membership
counterpart to Compute's "Associate/replace IAM instance profile," which
works from the instance side. **Delete Instance Profile** deletes a
DLD-owned profile after a simple yes/no confirmation -- but first it
checks the profile, and if a role is still in it clasm refuses, before
asking anything, and names the role to remove first (the same words as
`iam delete-instance-profile`). **Delete Role** is gated behind type-to-confirm and cascades to
the role's own dedicated policy (if created by a template and unused
elsewhere) -- the most destructive
action in this menu, which is why it's last. clasm never creates,
modifies, or deletes IAM *users* -- this domain is scoped entirely to
roles, instance profiles, and policies. See `DESIGN.md`, "IAM
Profile & Role Management Domain."

## RDM Backup & Restore Menu

Choosing RDM Backup & Restore presents the Invenio RDM backup/restore
operations, grouped generate -> archive -> restore, SQL before
OpenSearch within each pair:

1. Generate SQL Backup
2. Archive SQL Backups to S3 (and trim local copies)
3. Archive OpenSearch Snapshot to S3
4. Restore SQL Backup from S3
5. Restore OpenSearch Snapshot from S3
6. RDM Index Health
7. Install Index Templates
8. Convert Log Indices

Every item starts by picking a target instance and runs its work on that
instance over SSM, so the instance must be SSM-reachable and have the
AWS CLI installed -- clasm checks for the CLI up front and reports one
clear error rather than letting each subsequent step fail. **Generate
SQL Backup** discovers the instance's live Postgres container and
database identity (reconciling it against `rdm_postgres_config`, see
Configuration below) and runs `pg_dump` into the instance's backup
directory; it generates the local dump and stops there. **Archive SQL
Backups to S3 (and trim local copies)** copies the dumps in that
directory to a bucket you pick, independently verifies each upload, then
optionally deletes the verified local copies and `fstrim`s the volume,
reporting bytes freed -- it is the same workflow that manages the
nightly cron job's output, which is why it is separate from Generate SQL
Backup rather than chained to it. **Archive OpenSearch Snapshot to S3**
does the equivalent for OpenSearch's snapshot repository directory
(configured separately from the SQL backup directory). Both of these two
items also have a non-interactive command-line form once you trust them
enough for unattended use -- see "Non-interactive (CLI) Usage" below; a
successful interactive run of either prints the exact command that
reproduces it. The two
**Restore** items are the reverse: pick a target instance, pick an
archive from S3, and load it back. Restore OpenSearch also puts right what a
restore without global state leaves missing -- index templates and the audit log's
and job logs' data streams -- and its exit status is the index health check's (see
"What Restore OpenSearch does after the load" below). Both are gated behind
type-to-confirm on the exact instance ID or Name tag, and neither keeps
any recall history of the last instance used -- restoring is a rare,
deliberate action, and clasm deliberately does not pre-position the
cursor on a previous target. See `DESIGN.md`, "RDM Backup &
Restore Domain" for the full prompt sequence and the snapshot scope.

**RDM Index Health** is read-only: it picks an instance, reads that
instance's own OpenSearch through SSM, and shows whether the audit log and
the job logs are what the RDM admin pages need. It changes nothing, so it has
no confirmation. See "Non-interactive (CLI) Usage" below for what it checks.
**Install Index Templates** is its repair for one cause of a failing check: it installs
the index templates the instance's app would install and the instance lacks (see below).
**Convert Log Indices** is the other half of that repair: it turns the audit log and job logs
back into real data streams, copy first (see below). It takes the production gate described
there.

### File ownership on the instance

clasm reaches an instance over SSM, which runs commands as root, so
anything it writes would be root-owned and unwritable by the account the
RDM services run as. To prevent that, every workflow that writes into a
backup directory makes that directory belong to the **`ubuntu`** user
(the account that owns `/Sites/<repo>` and runs `invenio-cli`), looking
up `ubuntu`'s uid and gid on the instance each time. You do not create or
`chown` these directories by hand.

| Directory | Owner and mode | What clasm does |
|---|---|---|
| SQL backups (e.g. `/opt/rdm_sql_backups`) | created as `ubuntu:www-data`, `0770`; an existing directory is **left as it is** | **Generate SQL Backup** creates the directory only if it is missing, and never changes an existing one's owner, group or mode. After a successful dump it hands that one new dump to `ubuntu`, in the directory's own group, mode `0664`, so the cron script's same-day overwrite works. A failed dump changes no ownership. |
| OpenSearch backups (e.g. `/opt/rdm_opensearch_backups`) | `ubuntu:ubuntu`, `0775` | **Archive** and **Restore OpenSearch Snapshot** create or repair the directory before using it. **Restore** also hands everything it synced down to `ubuntu`. |

Creating or repairing a directory never deletes anything and never
recurses into what is already there. The one workflow that changes
ownership below the top level is Restore OpenSearch Snapshot (after its
sync); Generate SQL Backup changes only the dump it just made.

**OpenSearch needs one extra condition.** The search container writes to
its snapshot repository as uid 1000, so `ubuntu` must also be uid 1000 on
the instance. Both OpenSearch workflows check this first and, if it is
not, stop before changing or deleting anything, naming both uids. The
group id is not compared: on the current images `ubuntu` is uid 1000 but
gid 1001. Generate SQL Backup has no such condition, because nothing in
a container writes into the SQL directory.

clasm refuses to set ownership on `/` or on a relative path, since these
steps run as root on a directory you type.

An existing SQL backup directory keeps whatever owner, group and mode it
has. That matters because the cron that writes the nightly dumps on an
RDM host is the site's own: on caltechauthors-v13 and new-data it runs
as `rsdoiel`, through the `www-data` group, so a directory re-owned to
`ubuntu:ubuntu 0750` locks it out. An earlier clasm did exactly that, and
caltechauthors-v13's dumps stopped on 2026-09-30 (DR-0183).

## Configuration Menu

Choosing Configuration presents:

1. Show current config
2. Edit regions
3. Edit backup directory rules
4. Edit RDM Postgres config
5. Edit Origin tag config
6. Edit cloud-init extraction security groups
7. Save

Edits happen against an in-memory working copy -- nothing is written to
`~/.clasm` until you explicitly choose **Save**; quitting with unsaved
changes pending warns first. **Edit regions** adds/removes which AWS
regions clasm operates against (takes effect the next time clasm is
launched, not live). **Edit backup directory rules** adds/removes the
glob-pattern-to-directory rules the RDM Backup & Restore domain uses to
pre-fill its "Backup directory" prompt. **Edit RDM Postgres config**
adds/removes the per-instance Postgres container/database/user rules the
same domain's SQL workflows use; those workflows also discover this
information live and offer to record what they find here, so it is
rarely edited by hand. **Edit Origin tag config** sets the tag
key and which value means "DLD-owned" for the IAM domain's read-only
guard (see IAM, above). **Edit cloud-init extraction security groups**
picks, region by region, the security group for the temporary instance that
reads an AMI's cloud-init: it lists that region's groups, marks each as allowing
outbound HTTPS or not, and refuses one that does not. See `DESIGN.md`,
"Configure clasm Domain."

## Command-line Options

`-config <path>`
: path to clasm' own YAML config file (regions, backup directory rules,
  Origin tag config); defaults to `~/.clasm`. A directory at that path is
  treated as no config file, with a warning (see "Configuration"). AWS
  credentials are never
  read from here -- they remain the AWS SDK's responsibility. Can also
  be viewed/edited from within clasm itself via the Configuration domain.

`-debug`
: write a JSONL debug log of every AWS SDK call to
  `./clasm-debug-<timestamp>.jsonl` in the current directory. When
  diagnosing an unexpected AWS error, check this log first -- every
  entry has the exact API call, region, and either its output or error.

`-help [TOPIC]`, `-license`, `-version`
: standard informational flags. Each has a word form, which is the same thing:
  `clasm help`, `clasm license` and `clasm version`. `help` takes one optional
  topic, the page of one domain or concept (see "Getting Help"); `license` and
  `version` take no argument.

## Non-interactive (CLI) Usage

Beyond the flags above, clasm also accepts a `<domain> [<action>
[args...]]` path on the command line -- the same route you'd take
through the domain picker and its menus, expressed directly, so a menu
action you trust can be scripted or put in a crontab once it no longer
needs a human watching it:

- `clasm` (no path) -- the domain picker, as above.
- `clasm <domain>` -- jumps straight into that domain's own menu, as if
  you'd picked it from the domain picker yourself. Backing out with `q`
  returns you to the domain picker exactly as normal navigation would.
- `clasm <domain> <action>` -- jumps straight into that one action's own
  interactive prompts, skipping the domain menu. Once it finishes,
  you're back at that domain's menu, same as choosing the action
  normally would leave you.
- `clasm <domain> <action> <arg1> <arg2> ...>` -- runs the action
  non-interactively: no prompts, no confirmation, and a real process
  exit status (0 success, 1 the action itself failed, 2 a usage error --
  an unrecognized domain/action name or the wrong number of arguments; 69
  for an AWS that cannot be reached, whether while the form loads its data at
  startup or, for the Compute power-state forms, while it runs).
  Safe to use in an unattended job: a mistyped invocation fails
  immediately with a clear message rather than hanging, waiting for
  input from a terminal that isn't there.

**This feature is experimental and under active development. The
command terms (domain and action names, and the order and meaning of
their arguments) and the output formats are not stable and will change
before 1.0, as menu labels are shortened and the forms are refined from
use. Expect to edit any script you write against it, and check the
release notes when you upgrade.**

Command names are derived from the menu labels by a fixed rule:
lowercase, `&` becomes `and`, parenthetical asides are dropped, a
possessive `'s` is dropped, and every other run of punctuation and
spaces becomes one hyphen (so "Resize instance's root volume" is
`resize-instance-root-volume`). Every domain has a name, so
`clasm <domain>` works for all of them: `compute`, `key-management`,
`s3`, `tag-management`, `iam`, `rdm-backup-and-restore`, `rdm-migration` and
`configuration`.

Seven domains have actions with the full non-interactive form today:
**RDM Backup & Restore** (`rdm-backup-and-restore`, below), **RDM Migration**
(`rdm-migration`, "RDM Migration: run-recipe" below; its forms have no menu yet) and the
read-only "Show" actions of **Compute** (`compute`), **Key Management**
(`key-management`), **IAM** (`iam`), **S3** (`s3`) and **Tag Management**
(`tag-management`), described under "Read-only forms". A path *under*
the remaining domain, Configuration (`clasm configuration edit-regions`), is
a usage error saying it has no CLI sub-commands yet. An action slug is valid
only under its own domain.

The RDM actions:

`archive-sql-backups-to-s3 <instance> <directory> <bucket> <trim-days-or-"">`
: the non-interactive form of **Archive SQL Backups to S3 (and trim
  local copies)**. `<instance>` matches an instance's Name tag first,
  falling back to its instance ID if no Name matches -- an error, never
  a guess, if either matches more than one instance. `<trim-days-or-"">`
  mirrors the interactive prompt exactly: an empty string (`""` on most
  shells) keeps every local copy, `0` deletes every file successfully
  archived, and a positive integer deletes only files older than that
  many days.

`archive-opensearch-snapshot-to-s3 <instance> <directory> <bucket> <cleanup-days-or-"">`
: the non-interactive form of **Archive OpenSearch Snapshot to S3**.
  Same instance-matching rule as above. `<cleanup-days-or-"">` is a
  *different* threshold from the SQL form's trim argument -- it governs
  deleting this instance's own previously-archived snapshots already in
  S3, never anything on the instance itself or the snapshot this run
  just created. An empty string skips cleanup entirely; unlike the SQL
  form, `0` is not a valid choice here.

`generate-sql-backup <instance> <directory>`
: the non-interactive form of **Generate SQL Backup**: writes a gzipped
  `pg_dump` of the instance's RDM database into `<directory>` on the
  instance, named `<container>-<database>-<date>.sql.gz`, and makes the
  directory and its dumps belong to the service user (see "File ownership
  on the instance"). The Postgres container and database are discovered on
  the instance exactly as the interactive form does, and saved to `~/.clasm`
  the first time. It needs only Docker on the instance, not the AWS CLI. There
  is no confirmation: it writes one file and changes nothing else. A second
  run on the same day **replaces that day's dump**, as the instance's own backup
  script does. The interactive form prints this command after a run.

~~~shell
clasm rdm-backup-and-restore generate-sql-backup caltechauthors-v13 /opt/rdm_sql_backups
clasm rdm-backup-and-restore archive-sql-backups-to-s3 \
  caltechauthors-v13 /opt/rdm_sql_backups \
  s3://sql-backups.library.caltech.edu ""
~~~

`rdm-index-health [-text|-json] [-wait <duration>] <instance>`
: the non-interactive form of **RDM Index Health**, read-only and safe to run
  against production. It exists because the restore defect behind caltechauthors
  issue #185 was invisible: every layer answered HTTP 200 while the admin
  audit-logs page silently stopped updating. The one signal that failed was
  `_shards.failed` in the body of the page's own query, so the check runs that
  query. It reports, and fails on:
  - an **index template** the app would install that the instance lacks (the
    expected names are read from the app itself, so the list matches the
    installed RDM version; if the app's list cannot be read the report says so
    and calls no template missing);
  - the audit log (the alias `<prefix>auditlog`) or the job logs (the stream
    `<prefix>job-logs`) being a **plain index** or an **orphaned `.ds-` backing
    index** instead of a real data stream;
  - `resource.type`, `action`, `user.id` (audit log) or `level` (job logs) mapped
    as `text` -- `keyword` is right;
  - the page's aggregation reporting any failed shard, or an error.

  It runs on the instance through SSM against `localhost:9200`, with no
  credentials, and every name it queries is exact -- never a wildcard -- so a
  kept copy such as `auditlog-fix-old` cannot fail a healthy instance; indices
  that only *look* like logs are listed as "informational" and never fail. The
  index prefix is read from `SEARCH_INDEX_PREFIX` in the app's `invenio.cfg`
  under `/Sites`. OpenSearch takes about three minutes to answer after a boot, so
  the check waits up to `-wait` (default 5m; `0` checks once) before giving up.

  `-json` writes one document with `healthy` and `problems`; if the check cannot
  be made, stdout is instead `{"error":{"class","code","message"}}`, carrying the
  exit class's name (`unavailable`, `no_input`, `data`, `internal`). **Exit status:** 0 healthy; 1 a problem was
  found (the report is still printed); 2 usage; 65 the instance's output could
  not be read; 66 no app (`invenio.cfg`) found on the instance; 69 the instance
  or its OpenSearch did not answer, or wants credentials; 70 internal.

~~~shell
clasm rdm-backup-and-restore rdm-index-health caltechauthors-v13
clasm rdm-backup-and-restore rdm-index-health -json -wait 0 caltechauthors-v13 | jq .problems
~~~

`install-index-templates [-text|-json] [-wait <duration>] <instance>`
: the non-interactive form of **Install Index Templates**. A restore that does
  not bring the cluster's global state back (`include_global_state:false`, which
  clasm's restore uses) drops **every** index template; without them the app's
  first write creates plain, dynamically mapped indices, and the admin audit-logs
  page silently stops updating (caltechauthors #185). This puts the templates back
  by running **the app's own routine** as the service user on the instance, so
  they match the installed RDM version and the instance's `SEARCH_INDEX_PREFIX`;
  clasm carries no template of its own, which would go stale. It covers **every**
  template the app would install, not only the log ones, and only the **missing**
  ones: an existing template is never overwritten, so a run with nothing missing
  says so, changes nothing and exits 0, and a second run is a no-op. It touches no
  index and has no confirmation gate, because installing a template is additive
  and undone by deleting it. It needs `uv` at `/home/ubuntu/.local/bin/uv` and the
  app's `.env` on the instance, found by convention; an instance laid out
  otherwise stops with exit 66 before writing anything. The output names what was
  installed, what was already present, and any template the routine could not
  install (those are exit 1, after the others have been installed and shown).
  `-json` writes one document; a run that could not be made writes
  `{"error":{"class","code","message"}}`. OpenSearch takes about three minutes to
  answer after a boot, so it waits up to `-wait` (default 5m; `0` checks once).
  **Exit status:** 0 done, or nothing to do; 1 a template failed to install, or one
  reported installed is not there; 2 usage; 65 output not readable; 66 no app, `uv`
  or `.env`; 69 the instance or OpenSearch did not answer; 70 internal (the app's
  routine crashed or listed nothing, or it tried to overwrite a template). Run
  **RDM Index Health** afterwards to confirm.

~~~shell
clasm rdm-backup-and-restore install-index-templates caltechauthors-rsdoiel-v13b
clasm rdm-backup-and-restore rdm-index-health caltechauthors-rsdoiel-v13b
~~~

`convert-log-indices [-text|-json] [-wait <duration>] [--confirm <instance-id-or-name>] <instance>`
: the non-interactive form of **Convert Log Indices**. A restore that does not
  bring the cluster's global state back leaves the audit log and the job logs as
  an **orphaned `.ds-` backing index** (the audit log's old history) and/or a
  **plain, dynamically mapped index** with the stream's name (what the app wrote
  once the templates were gone). The admin pages aggregate on keyword fields, so
  they silently stop working (caltechauthors #185). This turns them back into
  real data streams. **Run `install-index-templates` first:** a stream needs its
  template, and without one the form refuses and changes nothing.

  The order is fixed and is the safety, rehearsed by hand on a test instance and
  then run on CaltechAUTHORS production: (1) read-only preconditions; (2) create
  the **copies**, `clasm-fix-auditlog-orphan`, `clasm-fix-auditlog-plain`,
  `clasm-fix-job-logs-plain` (named outside the template's pattern, since a
  holding index named `<prefix>auditlog*` would itself be taken for a stream),
  and copy the originals into them, verifying the orphan's copy by count; (3) take
  the alias off both, then delete the orphan, which has to go first because its
  name is exactly what the stream's first backing index must be; (4) copy what the
  app wrote in the meantime until the plain index and its copy agree (it gives up
  after three tries, with the plain index still in place); (5) delete the plain
  index and create the stream back to back, because from then the app's writes
  land in the stream; (6) load the copies into the stream and verify it holds at
  least what they hold. Long copies run as polled tasks, one SSM call each, so
  nothing waits on one long call.

  **The copies are kept, named in the output, and never deleted by clasm.** A
  failure at any step leaves every document in the orphan, the plain index, the
  stream or a copy, and the error names the copies; remove them yourself once the
  pages are confirmed. The copies roughly double the space those two indices take
  until you do. A stream already in place is a no-op (exit 0), and a state clasm
  will not convert is **refused with the reason and nothing is changed** (exit 1):
  no data-stream template, a copy name already taken by an earlier run, more than
  one orphaned generation, an orphan that is not generation 000001, or a stream
  that exists next to a plain index of its name.

  **Confirmation.** On an instance whose **live** `Environment` tag is
  `production` the run is a dry run unless confirmed (DR-0180): with
  `--confirm <instance-id-or-name>` it runs; from a terminal it prints the plan
  and asks you to type the instance ID or Name tag; with no terminal it prints the
  plan, says `Nothing was changed` and exits 0. Any other instance, tagged or not,
  runs with no confirmation; `--confirm` is accepted and checked there too, so a
  script can pass it always. If the tag cannot be read the form fails (it never
  assumes an instance is safe). Progress goes to stderr and the result to stdout;
  with `-json` the plan also goes to stderr and stdout is one object whose
  `declined` says nothing was done. OpenSearch takes about three minutes to
  answer after a boot, so it waits up to `-wait` (default 5m; `0` checks once).

  **Exit status:** 0 converted, nothing to convert, or a dry run; 1 refused, or a
  step failed (the copies hold every document); 2 usage, including a `--confirm`
  that is not the target; 65 output not readable; 66 no app on the instance; 69
  the instance, OpenSearch or the tag lookup did not answer; 70 internal. Run
  **RDM Index Health** afterwards to confirm.

~~~shell
clasm rdm-backup-and-restore install-index-templates caltechauthors-test-v13
clasm rdm-backup-and-restore convert-log-indices caltechauthors-test-v13
clasm rdm-backup-and-restore rdm-index-health caltechauthors-test-v13
~~~

The archive forms run every safety check the interactive menu does first
(confirming the AWS CLI is present on the target instance, resolving and
checking access to the destination bucket) -- only the interactive
confirmation prompt is skipped. After a successful *interactive* run of
any of these three actions, clasm prints the exact non-interactive command
that reproduces it, ready to copy into a script or crontab entry.

### RDM Migration: run-recipe

`clasm rdm-migration run-recipe` runs an upgrade *recipe* on an instance over SSM, and
`clmpm run-recipe` runs the same recipe on a Multipass VM. A recipe is a directory of
numbered shell scripts that lives in the RDM repository, on the branch being upgraded
(for example `upgrade/v13-to-v14/`); clasm owns only the plumbing, and the scripts hold
what differs between releases. A person can run any script by hand without clasm.

~~~
upgrade/v13-to-v14/
  00_preflight.sh     # step: preflight    # changes: nothing
  10_load.sh          # step: load         # changes: database,indices   # detached: yes
  20_verify.sh        # step: verify       # changes: nothing
~~~

Files named `NN_name.sh` (two or more digits) are the steps, run in order of the number,
so `100_x` follows `20_y`. Any other file is ignored, and the dry run lists it so a mistyped
name does not vanish. A script starts with header lines in its leading comment block (a
blank or non-comment line ends the block); a script without one is refused:

| Header | Required | Meaning |
|---|---|---|
| `# step: NAME` | yes | The name `--from` and the log use (letters, digits, `-`, `_`). |
| `# changes: nothing\|database\|indices\|host` | yes | What the step changes; a comma list is allowed, `nothing` stands alone. |
| `# timeout: SECONDS` | no (600) | The ceiling for the step, detached or not. |
| `# detached: yes` | no | Run it in the background with a log and a finish marker, and poll it. |
| `# user: root\|ubuntu` | no (root) | Who runs it. |

~~~bash
# Without --apply nothing runs: the plan, and what the production gate would stop.
clasm rdm-migration run-recipe caltechauthors-test-v14 upgrade/v13-to-v14 SNAP=rdm-20261118
# Run it. -json puts one JSON line per step on stdout and the progress on stderr.
clasm rdm-migration run-recipe --apply -json caltechauthors-test-v14 upgrade/v13-to-v14 SNAP=rdm-20261118
# A step failed: fix it, then resume from that step.
clasm rdm-migration run-recipe --apply --from load caltechauthors-test-v14 upgrade/v13-to-v14 SNAP=rdm-20261118
# The Multipass equivalent (every VM is treated as protected: -confirm for database/index steps).
clmpm run-recipe -apply -confirm caltechauthors-rsdoiel-rehearse upgrade/v13-to-v14 SNAP=rdm-20261118
~~~

Parameters are `NAME=value`, exported to every step along with `APPLY=yes` (set by
`--apply`; you cannot pass it). A name is capitals, digits and `_`; a value is letters,
digits and `. _ : / @ = + , -` only, so nothing in it can be read as shell. Instance ids,
bucket names and other production details arrive this way and never live in a recipe.

**The gate.** On an instance whose live Environment tag is `production` or `staged`, a step
whose header says `database` or `indices` is refused unless you pass
`--confirm <instance-id-or-name>`; the refusal comes before any step runs. `test` and
`development` instances need no `--confirm`.

**The log.** Each step leaves one JSON line: `step`, `file`, `start`, `seconds`,
`exit_class` (the workspace exit-code class: `ok`, `negative`, `data`, ..., or `timeout`),
`exit_code` and `counts`. A step reports a count by printing `COUNT name=value`; nothing
else a step prints is copied into the line, so a step must not print secrets or user data
as counts. The whole of a step's output is shown to you and kept in its log file on the
host under `/var/tmp/clasm-recipe/<run>/`. The run stops at the first failure and says
which step to resume from.

Exit status is the class of what happened: 0 ok; 1 the gate refused, or a step exited 1;
2 usage; 65 a bad recipe, or a step exited 65; 66 the recipe directory is missing; 69 the
instance could not be reached, or a step timed out; 70 a step exited with a code outside
the workspace table; any other table code is the step's own.

### Read-only forms

The read-only actions of Compute, Key Management and IAM share one set of
output options, described after the three domains.

#### Compute

The seven "Show" actions of the Compute domain have command-line forms.
They change nothing, ask nothing and need no confirmation; the only AWS
calls they make are reads. (The one exception to "no cost" is an AMI's
cloud-init, below, which is refused unless you ask for it.)

`show-instances`, `show-amis`, `show-launch-templates`
: the listings the Compute menu shows, from the same data. They take no
  arguments.

`show-instance-detail <instance>`, `show-ami-detail <ami>`
: the detail view for one resource. `<instance>` and `<ami>` match the
  Name tag first and fall back to the ID, exactly like the RDM forms; a
  name that matches nothing, or more than one resource, is a usage error
  (exit 2), never a guess.

`show-launch-template-detail [-versions] <template> [version]`
: one version's detail; `version` is a number (`2` or `v2`), `$Latest`,
  or left out for `$Default`. With `-versions` it lists every version
  instead (and takes no `version`). Diffing two versions is interactive
  only for now.

`show-export-cloud-init-for-an-instance-or-ami [-launch-temporary-instance [-security-group <sg-id>]] <instance-or-ami> [file]`
: the decoded cloud-init. Standard output receives the YAML and nothing
  else, so it can be piped; with `file` it is written there instead. An
  instance's cloud-init is one free read. An AMI's can only be read by
  launching a temporary, billable instance, so clasm refuses unless you
  add `-launch-temporary-instance`. That instance needs a security group
  that allows outbound HTTPS, or its SSM agent cannot register: name one with
  `-security-group`, or set the AMI's region in
  `cloud_init_extraction_security_groups` in `~/.clasm` (see "Configuration"). clasm checks the group first and refuses
  at once, exit 2, if it has no outbound rule for port 443. If an instance was
  launched with no user-data, or an AMI's source had none, a note goes to
  standard error, stdout is empty and the exit status is 0. For an AMI the
  result is the user-data of the instance the image was taken from (the most
  recent one recorded on it), decompressed if it was stored gzipped, as clasm's
  own launch templates do. While it waits, a redirected stderr gets one plain
  progress line every 30 seconds.

#### Creating a launch template and launching from it

Unlike the "Show" forms above, these two change things. Neither asks for
confirmation, so they can run from a script.

`create-launch-template-from-cloud-init-yaml [options] <cloud-init.yaml>`
: the non-interactive form of **Create launch template from cloud-init
  YAML**: version 1 of a new template. The wizard's prompts are options:

  ~~~shell
  clasm compute create-launch-template-from-cloud-init-yaml \
    --name caltechauthors-v14 --ami caltechauthors-v13-base \
    --instance-type m7i-flex.2xlarge --key-pair caltechauthors \
    --security-group sg-ada165d0 --subnet subnet-5870b473 \
    --iam-instance-profile rdm-backups \
    --name-tag caltechauthors-v14 --environment test \
    --root-volume-gb 250 cloud-init.yaml
  ~~~

  `--name`, `--ami` (a name or ID, in this account or an official Ubuntu image),
  `--instance-type`, `--key-pair`, `--security-group` (repeat it or separate with
  commas), `--subnet`, `--iam-instance-profile`, `--name-tag` and
  `--environment` (`production`, `development` or `test`) are required.
  `--project` defaults to the AMI's own project tag, and `--root-volume-gb` to
  the AMI's own size (it may not be smaller). IMDSv2 is always required, and
  instances launched from the template are tagged `Name`, `project`,
  `Environment` and `templateName`, the template's own name. `-json` prints
  `{template_id, name, version, region}`.

  Everything the wizard checks is checked, but nothing is offered as a fix:
  an instance type of the wrong architecture, needing ENA the AMI lacks, or not
  offered in the subnet's zone is refused (exit 2) with the reason, and so is a
  security group, subnet, key pair or instance profile that does not exist, an
  instance profile that is not SSM-capable, or a missing or empty cloud-init
  file. **The form never creates a key pair, an instance profile or a role**;
  the ones you name must already exist. A template name already in use is an
  AWS error (exit 1). Nothing is created unless every check passes.

`create-ec2-instance-from-launch-template [-text|-json] <template> [version]`
: the non-interactive form of **Create EC2 instance from launch template**.
  `<template>` matches the template's name or ID, and `version` is a number
  (`2` or `v2`), `$Latest`, or left out for `$Default`. It **launches one
  billable instance** and waits for it to be running, then prints the
  connection info (or, with `-json`, `{instance_id, state, public_ip, private_ip,
  region, template_id, template_name, version}`). The progress line goes to
  standard error, so standard output is the result alone. There is no
  terminate form yet; end the instance from the Compute menu.

`associate-replace-iam-instance-profile [-text|-json] <instance-name-or-id> <instance-profile-name>`
: the non-interactive form of **Associate/replace IAM instance profile**
  (DR-0185): puts the named profile on a running instance **in place** (no
  reboot, no relaunch), associating one if the instance has none and
  replacing the association if it has another. **Safe to repeat:** if the
  instance already has that profile, nothing is sent and it succeeds, so a
  script can put the restore role on and the original back without reading
  state first. There is no confirmation (the swap is reversible and destroys
  nothing); the old and the new profile are printed, or in `-json`
  `{instance_id, name, region, previous_profile, profile, action}` where
  `action` is `associated`, `replaced` or `unchanged`. The profile must
  already exist (a usage error, exit 2, if not) and must be SSM-capable: a
  profile none of whose roles has `AmazonSSMManagedInstanceCore` is refused
  with exit 1, because clasm manages instances over SSM and would lose this
  one. (The interactive menu shows SSM capability but does not refuse.)

`start-ec2-instance [-text|-json] [-no-wait] <instance-name-or-id>`
: the non-interactive form of **Start EC2 instance** (DR-0194). It reads the
  instance's **live** state from AWS (the listing clasm loaded at startup may be
  minutes old) and starts it only if it is stopped, then waits (up to five
  minutes) for it to be running and prints how to reach it, as the menu does.
  **Safe to repeat:** an instance that is already running sends nothing and
  succeeds (`nothing was changed`), and one that is already starting is waited
  out rather than sent a second start, so a script can say the state it wants
  without reading state first. An instance that is stopping (try again in a
  minute), shutting down or terminated cannot be started: exit 1, nothing sent.
  There is no confirmation: starting is reversible and destroys nothing. The
  progress line goes to standard error, so standard output is the result alone;
  in `-json` it is `{instance_id, name, region, previous_state, state, changed,
  public_ip, private_ip, ssm_start_session}`, where `changed` is false when
  nothing was sent. `-no-wait` sends the start and returns at once: the state is
  `pending`, no connection details are printed (none exist yet; the three
  address fields are empty), and the output ends with the command that checks
  it, `clasm compute show-instance-detail <id>`. A wait that gives up is exit 1
  and says the same command. An unreachable AWS is exit 69. The public address
  may differ from the last run unless the instance has an Elastic IP.

`stop-ec2-instance [-text|-json] [-no-wait] [--confirm <instance-id-or-name>] <instance-name-or-id>`
: the non-interactive form of **Stop EC2 instance** (DR-0194, DR-0195). It reads
  the live state and stops the instance only if it is running, then waits for it
  to be stopped. **Safe to repeat:** an instance that is already stopped sends
  nothing and succeeds, and one already stopping is waited out. A pending,
  shutting-down or terminated instance cannot be stopped: exit 1, nothing sent.
  Its EBS volumes persist and it can be started again. **An instance whose live
  `Environment` tag is exactly `production` is gated** like the destructive forms
  below: without `--confirm` it prints the plan and changes nothing (exit 0
  without waiting for input; at a terminal you are asked to type the instance ID
  or Name tag), and `--confirm <instance-id-or-name>` runs it. Any other
  instance, tagged or not, is stopped with no confirmation. `--confirm` is
  accepted on any instance and checked against it, so a script can always pass
  it; a value that is neither the instance's ID nor its Name tag is a usage error
  (exit 2) before any AWS call. In `-json` the object is `{instance_id, name,
  region, previous_state, state, changed, declined}`, where `declined` is true
  when the production gate stopped it (the plan then goes to standard error, so
  standard output stays one object). `-no-wait` sends the stop and returns at
  once with state `stopping`; the gate and the state check still apply. The wait,
  the check command and exit 69 are as for `start-ec2-instance`.

#### Key Management and IAM

`key-management show-key-pairs`
: the key pair listing (name, ID, fingerprint, type, region, tags). Only
  public information is listed; no private key is ever printed.

`iam show-roles`, `iam show-instance-profiles`, `iam show-policies`
: the IAM listings, including each item's `Origin` tag value and whether
  it is DLD-owned. Policies are the customer-managed ones. `show-roles` also
  reports whether each role is SSM-capable, which costs a few calls per role,
  so on an account with over a hundred roles it takes about twenty seconds,
  as the interactive view does.

`iam show-role-detail <role-name>`, `iam show-instance-profile-detail <instance-profile-name>`
: the detail view for one role or instance profile. IAM names are exact, so
  the argument is looked up directly (no Name-tag or ID matching); a name
  that does not exist is a usage error (exit 2). In `-json` a role's trust
  policy is embedded as a JSON document, not as an escaped string. Reading
  an attached or inline policy's *document* is interactive only for now.

`iam create-role-from-template [-text|-json] [--<parameter> <value>...] <template> <role-name>`
: the non-interactive form of **Create Role from Template** (DR-0186). The
  two words are the template and the new role's name; each template
  parameter is a named option, given as a plain name or ID as the prompts
  take them. `--help` lists the templates with their parameters. Template
  words and options:

  | Template | Parameters |
  |---|---|
  | `static-website-s3-cloudfront` | `--bucket` (required), `--distribution` |
  | `rdm-repository-instance` | `--backup-bucket` (required) |
  | `bridge-service` | `--log-group` (required) |
  | `patron-facing-service` | `--log-group` (required), `--secret`, `--bucket` |
  | `data-processing` | `--log-group`, `--data-bucket` (both required) |
  | `rdm-restore-source-read-only` | `--backup-bucket` (required), `--second-bucket`, `--key-prefix` |

  An unknown template, a missing required option, an option that belongs
  to another template, or a blank role name is a usage error (exit 2) before
  AWS is touched. It asks no confirmation, like the other creating forms,
  and creates the role, attaches the template's managed policy, then creates
  and attaches `<role-name>-policy`, tagged DLD-owned as the menu does. A
  role name already in use is an AWS error (exit 1). Prints the role and
  policy (or, with `-json`, `{role_name, role_arn, template,
  managed_policies, policy_name, policy_arn}`).

`iam delete-role [--confirm <role-name>] <role-name>`, `iam delete-instance-profile [--confirm <profile-name>] <profile-name>`
: the non-interactive forms of **Delete Role** and **Delete Instance Profile**
  (DR-0186), on the same gate as the Restore forms (DR-0180). With no
  `--confirm` and no terminal the plan is printed, nothing is changed, and
  the exit status is 0; with a terminal the plan is followed by the
  type-to-confirm prompt (type the name); `--confirm <name>` runs without a
  prompt. Here the value is the role's or profile's own **name**, exactly, and
  a mismatch is a usage error (exit 2) before any AWS call. The plan for
  `delete-role` lists each inline policy to delete, each managed policy to
  detach, the role, and, when the role has a `<role>-policy` it was created
  with, that policy ("if nothing else uses it", checked at delete time).
  Refusals that confirming cannot fix are errors (exit 1), also in a dry run:
  a role or profile that is not DLD-owned, a role that is still a member of an
  instance profile, and a profile that still contains a role (remove it first
  in the IAM menu). A name that does not exist is a usage error.

`iam create-instance-profile [-text|-json] <instance-profile-name> <role-name>`
: the non-interactive form of **Create Instance Profile** (DR-0188), the menu
  item that makes an instance profile from a role: the role template creates a
  role, but an instance needs a *profile*, which `compute
  associate-replace-iam-instance-profile` then puts on it. The role must exist
  (a usage error, exit 2, if not); a profile name already in use is an AWS error
  (exit 1). The profile is **tagged DLD-owned** with the configured `Origin`
  tag, so `iam delete-instance-profile` can remove it later. Every IAM
  role, policy and instance profile clasm creates is tagged this way, including
  the profile made by the pick-or-create step of a launch (DR-0189); profiles
  created by an earlier clasm are untagged, and clasm will not delete them until
  they are tagged in Tag Management. No confirmation: it creates and
  destroys nothing. Prints the profile and role (or, with `-json`,
  `{instance_profile_name, instance_profile_arn, role_name}`).

`iam remove-role-from-instance-profile [--confirm <profile-name>] <role-name> <profile-name>`
: the non-interactive form of **Remove Role from Instance Profile** (DR-0188),
  on the same gate as the delete forms: a dry run by default, `--confirm
  <profile-name>` to run (the **profile's** name, not the role's). Removing a
  role from a profile an instance uses cuts that instance's permissions at once
  -- SSM management included, if that role grants it -- so the plan says so; it
  can be undone by adding the role back. Both the role and the profile must be
  DLD-owned, and the role must currently be in the profile; refusals are exit 1,
  also in a dry run. It is the step that lets `iam delete-role` and `iam
  delete-instance-profile` proceed, since each refuses while the other still
  holds the role.

Timestamps in JSON are RFC 3339 in UTC (`2026-07-23T17:30:00Z`). In the
text view they keep the screen's `2026-07-23 17:30` layout.

#### S3 and Tag Management

`s3 show-buckets`
: the bucket listing: name, region, whether static website hosting is
  configured, and the `Purpose` tag (`website`, `backup`, `internal`, or empty
  when untagged). Browsing objects, lifecycle policies and the bucket editors
  stay interactive.

`tag-management show-all-tags <kind>`
: every resource of one kind with its **complete** tag set. As in the
  interactive view the kind is chosen first, since covering every kind at
  once would cost a tag lookup per bucket and per IAM resource every time.
  `<kind>` is one of `instance`, `ami`, `launch-template`, `key-pair`,
  `s3-bucket`, `iam-role`, `iam-instance-profile`, `iam-policy`,
  `ebs-volume`, `ebs-snapshot` or `network-interface`; anything else is a
  usage error that lists them. Each JSON record carries its `kind`,
  so `-jsonl` lines stay self-describing when several runs are concatenated.
  In the text view the tags are one `key=value, key=value` column, sorted by
  key; in JSON they are an object, `{}` when untagged. S3 is the slow kind
  (one `GetBucketTagging` call per bucket: about twenty seconds for 78
  buckets); IAM roles take under ten.

`tag-management show-untagged [-text|-json|-jsonl] [<kind>...]`
: the resources that **lack the `Origin` tag** (the key in `origin_tag`), so you
  can tag the existing fleet (DR-0192); read-only. With no kind it covers all
  eleven (the kinds of `show-all-tags`); name some to narrow it, and only those
  are read. A resource that has the key with a value **other than the DLD-owned
  one** is listed after the missing ones, marked `other: <value>`, because that
  is a decision for you, not a gap. With no DLD-owned value configured yet, any
  present value counts as another value. Each row carries the kind, ID, name
  (a volume, snapshot or interface has none, so its `Name` tag stands in),
  region, creation date where AWS reports one, the origin state and the tags it
  already has, which hint at whose it is. In `-json` and `-jsonl` the fields are
  `kind`, `id`, `name`, `region`, `created`, `origin_status` (`missing` or
  `other-value`), `origin_value` and `tags`, and the records stand alone; the
  text view ends with a note on what is left out. Left out: AWS service-linked
  IAM roles (counted in the note), AWS-managed policies, network interfaces an
  AWS service manages for you, and snapshots and AMIs other accounts own.
  Nothing listed is exit 0; an unknown kind is exit 2 and lists the kinds. The
  whole account takes a minute or two (a tag lookup per bucket and IAM
  resource); naming a kind is much quicker. The menu item of the same name
  shows the same report in the list view.

`tag-management tag-resource [-text|-json] [--replace] <kind> <name-or-id> --tag key=value [--tag key=value]...`
: add tags to **one resource** of any of the eleven kinds, from a script (DR-0192):
  the command-line counterpart of **Manage tags**, for backfilling `Origin` on what
  `show-untagged` lists. Options may come before or after the kind and the name.
  `<name-or-id>` is a name or ID for instances, AMIs, launch templates, key pairs and
  S3 buckets; an exact name for an IAM role or instance profile; a name or ARN for an
  IAM policy (the ARN is what `show-untagged` prints); an ID for an EBS volume,
  snapshot or network interface, which is found in whichever configured region has
  it. A tag that is **missing is added**. A tag that already has the **same value**
  is left alone and counts as done, so a loop over a report can be re-run. A tag that
  already has a **different value is refused** (exit 1, the key and both values
  named) and **nothing at all is changed**, not even the other tags, unless
  `--replace` is given. Nothing is ever removed. Tags are compared with what AWS
  reports at that moment, not with the listing the command started from. It asks no
  confirmation: adding a tag is reversible in Tag Management. A resource that does
  not exist, or a name that matches several, is a usage error (exit 2), as are a
  malformed `--tag`, a key beginning `aws:` (reserved by AWS), a key given twice, and
  an `Environment` value other than `production`, `development` or `test` (the
  production warnings read it; the menu only prints a note). S3 buckets are read,
  merged and written back, so their other tags survive. IAM roles, instance profiles
  and policies that are not DLD-owned can still be tagged: that is how ownership is
  recorded. The result is a line per resource (or, with `-json`, `kind`, `id`,
  `name`, `added`, `replaced` with `from` and `to`, `unchanged` and the resulting
  `tags`). Used with the report:

  ~~~shell
  clasm tag-management show-untagged -jsonl instance \
    | jq -r '.id' \
    | while read id; do clasm tag-management tag-resource instance "$id" --tag origin=dld; done
  ~~~

#### Configuration

`configuration show-current-config`
: the settings in `~/.clasm`: regions, backup directory rules, RDM Postgres
  rules, the Origin tag, and the per-region cloud-init extraction security
  groups. `-text` is the interactive "Show current config" screen; `-json` is
  one object with every setting, including `opensearch_backup_directories`,
  which the screen omits. It reads only the file: no AWS call is made. The
  editors and Save stay interactive, since a scripted edit would race any other
  run reading the file.

#### Output formats

Every read-only form takes one of:

| Option | Output |
|---|---|
| `-text` | The default: the screen layout, plain, with no colour. Columns are truncated as they are on screen; it is for people. |
| `-json` | One JSON document with complete values and the full tag set: an array for a listing, an object for a detail. An empty listing is `[]`. |
| `-jsonl` | Listings only: one compact JSON object per line, for streaming and `jq -c`. An empty listing writes nothing. A detail is a single object, so `-json` covers it. |

Giving more than one format is a usage error. JSON keys are `snake_case`
and are kept separate from clasm's internals, but they are experimental
like everything else here. Unknown or unset values are empty strings, not
the `unknown`/`none` placeholders of the text view.

Options come *before* the arguments (`show-instance-detail -json box`); a
word after an argument is an argument. `--help` on any form prints its
usage and options and exits 0.

A listing has no required argument, so `clasm compute show-instances`
alone opens the interactive view. Any option makes it a non-interactive
run, and `-text` is the way to ask for the default explicitly:

~~~shell
clasm compute show-instances -json | jq -r '.[] | select(.state=="stopped") | .name'
clasm compute show-instance-detail -json caltechauthors-v13 | jq .total_ebs_gib
clasm compute show-export-cloud-init-for-an-instance-or-ami caltechauthors-v13 > cloud-init.yaml
~~~

### Destructive forms: a dry run unless you confirm

The two **Restore** actions replace data on the target instance, so their
non-interactive forms share one rule, and it is not the AWS CLI's (whose
destructive commands just run): **a run is a dry run unless you confirm it.**

`restore-opensearch-snapshot-from-s3 [--confirm <instance-id-or-name>] <instance> <directory> <bucket> <source> <snapshot-name-or-latest> <index-prefix>`
: the non-interactive form of **Restore OpenSearch Snapshot from S3**. Every
  argument is explicit -- the directory and the index prefix have defaults in
  the menu, but a script should not restore from a default. `<source>` is the
  S3 prefix the snapshots were archived under (another instance's name when you
  restore a production backup onto a test box), and `<index-prefix>` is the
  name the indices carry *inside* the snapshot (for example `caltechauthors`,
  not `caltechauthors-v13`); they are different values, and mixing them up is
  the usual mistake. `<snapshot-name-or-latest>` is an exact snapshot name or
  the word `latest`.

`restore-sql-backup-from-s3 [--confirm <instance-id-or-name>] [--confirm <bucket>]... <instance> <bucket> <source> <backup-key-or-name-or-latest>`
: the non-interactive form of **Restore SQL Backup from S3**. The backup is a
  full S3 key, a file name, or `latest` (the most recently modified object under
  `<source>/`). `--confirm` may be repeated, for the file-location guard below.

What happens depends on how you run it:

- **With `--confirm <instance-id-or-name>`:** it runs, with no prompt. The value
  must equal the target instance's ID or its Name tag, exactly; anything else is
  a usage error (exit 2) before any AWS call. It prints one line saying what it
  is about to do, so a log shows what ran.
- **Without `--confirm`, from a terminal:** it prints the plan and then asks you
  to type the instance ID or Name tag, the same prompt as the menu.
- **Without `--confirm`, with no terminal** (cron, a pipe, a redirect): it prints
  the plan, says `Nothing was changed`, and exits 0 **without waiting for input**.

The plan is built from read-only calls -- which indices or database would be
replaced, the snapshot or backup chosen and its size, the directory -- so a dry
run is a real preview. One check cannot run in a dry run: for the OpenSearch
form, confirming that the snapshot holds indices matching the prefix needs the
snapshot downloaded and registered, so it runs in a confirmed run, before
anything is deleted.

##### Restore SQL's file-location guard

A restored RDM database carries its **file locations** -- for CaltechAUTHORS,
`s3://caltechauthors`, the content bucket. An instance that can write to that
bucket would write to production's content after the restore, so Restore SQL
checks first (DR-0187). The check is the same in the menu flow and the
command-line form.

1. **Read the locations.** The backup is a `pg_dump --column-inserts` file, so
   each file location is one `INSERT INTO public.files_location` line. The
   dry run streams the backup from S3 through the instance (`aws s3 cp - |
   gunzip | grep`), writing nothing to its disk; a multi-gigabyte backup takes
   a minute or more. A row clasm cannot read, or a scan that does not finish, is
   an error and nothing is changed: the guard never passes on what it could not
   read. After a confirmed run downloads the backup, the downloaded file is read
   again before anything is dropped, and a bucket the first scan did not see
   stops the restore.
2. **Judge each S3 bucket.** For every bucket the locations name, clasm asks
   IAM's policy simulator (`iam:SimulatePrincipalPolicy`) whether either of the
   instance's two ways of writing may do `s3:PutObject` or `s3:DeleteObject` on
   it: the **role of its instance profile**, and the **access key in
   `/Sites/.env`** (`INVENIO_S3_ACCESS_KEY_ID`, the key RDM's app uses; the
   user that owns it is found with `iam:GetAccessKeyLastUsed`). Only the key ID,
   never the secret, is read, and only its last four characters are printed.
   A non-S3 location (a local path) is listed and not checked.
3. **Anything that cannot be told is treated as writable**, with the reason
   printed: the instance has a key whose owner cannot be found, the simulator is
   refused (you need `iam:SimulatePrincipalPolicy`, `iam:GetAccessKeyLastUsed`
   and `iam:GetUser`), `/Sites/.env` cannot be read. The simulator reads identity
   policies and permission boundaries only; **a bucket policy that grants a
   write is not seen.**

The plan lists each bucket as `read-only` or `WRITABLE`, with how. **An instance
that can write to none of them -- the read-only restore role, no key -- is never
blocked.** For a writable bucket:

- **Command line, `--confirm`:** name the instance and also each writable
  bucket, `--confirm <instance> --confirm <bucket>`. The target confirmed but a
  writable bucket not is a refusal (exit 1): the plan and the flag to add are
  printed, and nothing is downloaded or dropped. No `--confirm` at all is still
  a dry run (exit 0), and it ends with the full command to apply. A `--confirm`
  value that is neither the instance nor a writable bucket is a usage error
  (exit 2); `--confirm` for a bucket with no `--confirm` for the instance is
  also exit 2.
- **Command line, from a terminal, no `--confirm`:** after the instance prompt,
  type each writable bucket's name.
- **Menu:** a warning names each writable bucket and how it is writable, then
  asks `Restore anyway?`; continuing is the confirmation.

Options come **before** the positional arguments (`clasm ... <leaf> --confirm
<name> <instance> ...`); an option after a positional word is treated as a
positional word. `--help` after the leaf name prints that leaf's usage.

~~~shell
# preview, then apply
clasm rdm-backup-and-restore restore-opensearch-snapshot-from-s3 \
  caltechauthors-test-v13 /opt/rdm_opensearch_backups \
  opensearch-backups.library.caltech.edu caltechauthors-v13 latest caltechauthors
clasm rdm-backup-and-restore restore-opensearch-snapshot-from-s3 \
  --confirm caltechauthors-test-v13 \
  caltechauthors-test-v13 /opt/rdm_opensearch_backups \
  opensearch-backups.library.caltech.edu caltechauthors-v13 latest caltechauthors
~~~

Exit codes are the same as for the other forms: 0 success (a dry run and a help
request included), 1 the action failed, 2 a usage error. A restore of OpenSearch
adds the classes of what it does after the load (next section): 1 also means the
restore finished but the index health check reports a problem, 65, 66, 69 and 70 are
as for those forms, and the error says the restore itself finished.

##### What Restore OpenSearch does after the load

A restore keeps `include_global_state:false`, which carries neither **index
templates** nor **data-stream definitions**. A restored instance therefore has
none, and the app's first write creates a plain, dynamically mapped audit-log and
job-logs index with `text` where the shipped templates say `keyword`; the admin
audit-logs page then silently stops updating (caltechauthors #185). So once the
snapshot is restored and verified and the local repository is cleaned up, Restore
goes on, in this order, and on **every** instance:

1. **Install the missing index templates**, as `install-index-templates` does;
2. **convert the audit log and job logs** if they came back as an orphaned `.ds-`
   index or a plain index, as `convert-log-indices` does -- copy first, the copies
   kept and named, never deleted by clasm (a snapshot taken before 2026-10-19
   holds the audit log as exactly that orphan, so this applies to older snapshots
   too); a healthy instance converts nothing;
3. **run RDM Index Health** and print its report.

**The health check's verdict is the restore's verdict.** A restore that leaves the
admin page broken exits 1 where it used to exit 0; the restore's own table is
printed first, so nothing is hidden. If a step cannot run or fails, the error says
the restore itself finished and names the form that repeats that step (all three
are also forms of their own, for an instance already in the state).

**There is no second confirmation.** The conversion deletes indices, but only
after verified copies, and the one confirmation the restore already takes names it:
the dry-run plan, the terminal prompt and the menu flow all say that after the load
clasm will install missing templates, convert any audit-log or job-logs index that
comes back plain or orphaned, and check health. A dry run still only reads; it runs
none of these. A second prompt after a long download would stall an unattended
`--confirm` run with the instance restored but not yet usable. The post-load steps
add the time of a conversion (about 306,000 audit-log documents on CaltechAUTHORS)
to a restore, run as polled tasks.

Two things a restore does to the repository directory that you may notice.
Before it downloads a snapshot it moves any `index-N` file and `index.latest`
already in the directory aside to `/var/tmp/clasm-stale-repo-<timestamp>/` on the
instance, because OpenSearch uses the highest `index-N` it finds and a leftover
one from an earlier Archive or Restore would hide the snapshot; it says how many
files moved and where, and deletes nothing. And it deletes every existing index
matching the prefix, including an audit-log backing index that a previous restore
left without a data stream.

## Configuration (`~/.clasm`)

An optional YAML file for clasm' own operational settings -- never AWS
credentials or profile selection. Can be viewed and edited from within
clasm itself (Configuration domain, above), or hand-edited directly. It is a
file: a **directory** at `~/.clasm` (installers before v0.0.14 left an empty one
behind, which made every command fail with "is a directory") is treated as no
config file, with one warning on standard error at startup; remove it with
`rmdir ~/.clasm`. **Save** in the Configuration domain replaces an empty directory
with the file, and never removes one that holds anything.

~~~yaml
config_version: 2
regions:
  - us-west-1
  - us-west-2
backup_directories:
  - pattern: "etd-*"
    directory: /opt/rdm_sql_backups
opensearch_backup_directories:
  - pattern: "etd-*"
    directory: /opt/opensearch_snapshots
rdm_postgres_config:
  - pattern: "etd-*"
    container_name: etd-db-1
    db_name: etd
    db_user: etd
  - pattern: "caltechauthors-*-v14"
    host: multipass
    container_name: caltechauthors-db-1
origin_tag:
  key: "Origin"
  dld_value: ""
cloud_init_extraction_security_groups:
  us-west-2: sg-ada165d0
~~~

`regions` narrows or changes which regions every listing and picker
operates against (default: us-west-1, us-west-2, if the file or key is
absent). `backup_directories` is an ordered list of `{pattern,
directory}` rules, glob-matched against an instance's Name tag, that
pre-fill the SQL backup workflows' "Backup directory" prompt (still
editable, never a silent default); `opensearch_backup_directories` is
the same shape and does the same job for the OpenSearch snapshot
workflows, kept separate because an instance's SQL and OpenSearch
directories are unrelated paths. `rdm_postgres_config` is an ordered
list of `{pattern, container_name, db_name, db_user}` rules for the RDM
SQL workflows; `db_name`/`db_user` fall back to the instance's own Name
tag when unset, while `container_name` is never guessed -- it is either
discovered live and saved back here, or edited by hand. `origin_tag`
names the tag the IAM domain treats as its DLD-ownership convention --
`key` defaults to `"Origin"`, `dld_value` defaults to empty (meaning no
value is recognized as DLD-owned yet, until your group settles on one).

**`config_version` and `host` (DR-0206).** `config_version` is the file's schema
version. clasm and clmpm write the current one (2) on every save; a file with
none is version 1. A program that finds a version newer than it understands
**refuses the file and exits 78**, naming the version, rather than ignore fields
it does not know and drop them on the next save. Each rule in `backup_directories`,
`opensearch_backup_directories` and `rdm_postgres_config` may carry
`host: aws` or `host: multipass`; no `host` means `aws`. clasm reads only
AWS rules and clmpm only Multipass rules, so a broad pattern cannot send a
restore to the wrong kind of host. Any other `host` value is a config error
(exit 78). The Configure clasm display shows the version and marks a Multipass
rule `[multipass]`. `written_by` records which program and release last saved the file
(for example `clasm 0.0.13`); it is informational and nothing reads it. **Before adding a Multipass rule, install this release of
clasm on every machine that shares or copies your `~/.clasm`:** a 0.0.12 binary
ignores both fields and would treat the rule as an AWS rule.

**clasm tags what it creates with this tag** (DR-0189, DR-0190), the same key
and value everywhere, read at each create. IAM roles, policies and instance
profiles; EC2 instances **and their volumes and network interfaces**, launch
templates (the template, and what it launches), AMIs **and their snapshots**,
key pairs (created or imported), and the temporary instance that reads an AMI's
cloud-init; and S3 buckets (next to `Purpose`). Nothing is added when the key or
the value is empty, and a tag the request already carries keeps its own value.
Launches from a launch template are tagged too (DR-0191): AWS merges the tag
into the template's own, dropping nothing, so this covers templates made before
the tag existed. Not tagged: S3 objects (the archives are identified by bucket
and prefix); new versions of a template (they inherit the source version's
tags); and anything that already existed, which stays untagged until you tag it in Tag Management. Only the IAM
domain reads the tag today, to decide what is DLD-owned; EC2 and S3 listings
still show everything.
`cloud_init_extraction_security_groups` maps a region to the ID of an existing
security group for the temporary instance that reads an AMI's cloud-init (Show/export
cloud-init, AMI branch); a security group belongs to one region, hence the map.
It **must allow outbound HTTPS**: the instance's SSM agent has to reach the SSM
endpoints to register, and in an account whose VPC default security group has no
outbound rules the extraction would otherwise time out. A region with no entry
uses its default group, and clasm refuses up front (rather than after three
minutes and a billable launch) if it finds that group has no outbound rule for
port 443. Set it from Configure clasm, "Edit cloud-init extraction security
groups", or by hand.
See `DESIGN.md`, "Configuration" for the full schema and
validation behavior.

## Getting Help

`clasm help` (the same as `clasm -help`) prints the manual page of clasm, as
`man clasm` would. `clasm help TOPIC` prints the page of one topic, and the same
pages are installed as man pages:

| Page | Topic | What it covers |
|---|---|---|
| `clasm-compute(1)` | `compute` | EC2 instances, AMIs and launch templates |
| `clasm-key-management(1)` | `key-management` | SSH key pairs |
| `clasm-s3(1)` | `s3` | buckets, static websites, lifecycle policies |
| `clasm-tag-management(1)` | `tag-management` | tags on every resource kind |
| `clasm-iam(1)` | `iam` | roles, instance profiles and policies |
| `clasm-rdm-backup-and-restore(1)` | `rdm-backup-and-restore` | the SQL and OpenSearch backup, restore and index-health lifecycle |
| `clasm-rdm-migration(1)` | `rdm-migration` | running an upgrade recipe |
| `clasm-configuration(1)` | `configuration` | `~/.clasm` |
| `clasm-cli(7)` | `cli` | running clasm without the menus |
| `clasm-exit-codes(7)` | `exit-codes` | the exit status of the command-line forms |

Step-by-step checklists for standing up an RDM v13 or v14 instance, in the TUI
and on the command line, are in `rdm-instance-checklists.md`, next to this manual.

An unknown topic is a usage error (exit 2) that lists the valid ones. `help`,
`version` and `license` are reserved words, in clasm and in clmpm: no domain,
action or verb is named one.

`clmpm help` works the same way, with a page for every verb (`clmpm help
restore-sql`, which is also the man page `clmpm-restore-sql(1)`) and the concept
pages `verbs`, `restore`, `preflight`, `sizing` and `exit-codes` (section 7).

File an issue at
<https://github.com/caltechlibrary/clasm/issues>.
