# Checklists: standing up an RDM instance on AWS

These checklists were written for clasm v0.0.15. Each takes you from nothing to a
running EC2 instance whose cloud-init has finished, for Invenio RDM v13 or v14, either
in the TUI (`clasm`) or on the command line (`clasm compute ...`). They stop there:
loading data and starting the application are covered by the site's own setup script
and by `clasm rdm-backup-and-restore`. Work down a list and tick each box. If your
clasm is not v0.0.15, check these against `clasm help compute` first.

## Before you start (v13 and v14)

- [ ] `clasm` starts and prints `authenticated as AWS account ...`.
- [ ] Pick the **cloud-init file**: the `cloud-init.yaml` at the top of the site's RDM
      repository, on the branch that carries the version you want (v13 or v14).
- [ ] Collect these values. Each must already exist; clasm never creates them here.

  | Value | Where to find it |
  |---|---|
  | `NAME` | Your choice, `<site>-<owner>-<version>`, for example `caltechauthors-test-v13` |
  | `AMI` | An Ubuntu 24.04 LTS image of the instance type's architecture (x86_64 for the Caltech RDM files) |
  | `TYPE` | At least 4 CPUs and 16 GiB memory (OpenSearch needs a 4 GB heap), for example `m7i-flex.2xlarge` |
  | `DISK_GB` | Root volume, at least 40; the site's recipe or Tom says if it needs more |
  | `KEY` | `clasm key-management show-key-pairs -text` |
  | `SG` | `aws ec2 describe-security-groups`. **Never the group shared with production.** |
  | `SUBNET` | The VPC console, or a running instance's `show-instance-detail` |
  | `PROFILE` | `clasm iam show-instance-profiles -text`; it must be SSM-capable |

- [ ] The environment tag is `test` or `development`. Never `production` or `staged`.
- [ ] No launch template called `NAME` exists:
      `clasm compute show-launch-templates -text`.

## Standing up a v13 instance with the TUI

- [ ] Check out the v13 branch of the RDM repository; note the path of its
      `cloud-init.yaml`.
- [ ] Run `clasm`, choose **Compute**.
- [ ] Choose **Create launch template from cloud-init YAML**.
- [ ] Give the path of the v13 `cloud-init.yaml`.
- [ ] Pick the base `AMI`.
- [ ] Answer the prompts with your values: `TYPE`, `KEY`, `SG`, `SUBNET`, `PROFILE`, the
      `Name` tag `NAME`, the environment, and `DISK_GB`.
- [ ] Enter the template name `NAME`, then confirm.
- [ ] Choose **Create EC2 instance from launch template**, pick `NAME`, press Enter to
      accept version `$Default`, then confirm. clasm waits until the instance is running.
- [ ] Choose **Show instance detail**, pick `NAME`; check type, security group, profile
      and the `Name` and `Environment` tags.
- [ ] Wait for cloud-init (clasm does not wait for it on this path). In a terminal:
      `aws ssm start-session --target INSTANCE-ID`, then
      `cloud-init status --wait --long`.
- [ ] The status is `done`. If it says `error` or `degraded` with errors, read
      `/var/log/cloud-init-output.log`; a full disk can hide behind `done`, so check
      `df -h /` too.

## Standing up a v13 instance with the command line

- [ ] Set the values once:

  ~~~shell
  NAME=caltechauthors-test-v13
  CI=~/WorkLab/caltechauthors/cloud-init.yaml   # on the v13 branch
  ~~~

- [ ] Create the launch template (nothing is created unless every check passes):

  ~~~shell
  clasm compute create-launch-template-from-cloud-init-yaml \
    --name "$NAME" --ami AMI --instance-type TYPE --key-pair KEY \
    --security-group SG --subnet SUBNET --iam-instance-profile PROFILE \
    --name-tag "$NAME" --environment test --root-volume-gb DISK_GB "$CI"
  ~~~

- [ ] Launch from it. This starts a billable instance and waits until it runs:

  ~~~shell
  clasm compute create-ec2-instance-from-launch-template "$NAME"
  ~~~

- [ ] Check it:

  ~~~shell
  clasm compute show-instance-detail -text "$NAME"
  ~~~

- [ ] Wait for cloud-init, then expect `status: done`:

  ~~~shell
  aws ssm start-session --target INSTANCE-ID
  cloud-init status --wait --long
  ~~~

- [ ] If it did not finish cleanly, read `/var/log/cloud-init-output.log` and check
      `df -h /`.
- [ ] A refusal exits 2 and names the reason (wrong architecture, missing key pair, a
      profile without SSM). Fix that value and run the same command again.

## Standing up a v14 instance with the TUI

- [ ] Check out the v14 branch of the RDM repository; note the path of its
      `cloud-init.yaml`.
- [ ] Run `clasm`, choose **Compute**.
- [ ] Choose **Create launch template from cloud-init YAML**.
- [ ] Give the path of the v14 `cloud-init.yaml`.
- [ ] Pick the base `AMI`.
- [ ] Answer the prompts with your values: `TYPE`, `KEY`, `SG`, `SUBNET`, `PROFILE`, the
      `Name` tag `NAME` (use `-v14`), the environment, and `DISK_GB`.
- [ ] Enter the template name `NAME`, then confirm.
- [ ] Choose **Create EC2 instance from launch template**, pick `NAME`, press Enter to
      accept version `$Default`, then confirm. clasm waits until the instance is running.
- [ ] Choose **Show instance detail**, pick `NAME`; check type, security group, profile
      and the `Name` and `Environment` tags.
- [ ] Wait for cloud-init (clasm does not wait for it on this path). In a terminal:
      `aws ssm start-session --target INSTANCE-ID`, then
      `cloud-init status --wait --long`.
- [ ] The status is `done`. If it says `error` or `degraded` with errors, read
      `/var/log/cloud-init-output.log`; a full disk can hide behind `done`, so check
      `df -h /` too.

## Standing up a v14 instance with the command line

- [ ] Set the values once:

  ~~~shell
  NAME=caltechdata-test-v14
  CI=~/WorkLab/caltechdata/cloud-init.yaml   # on the v14 branch
  ~~~

- [ ] Create the launch template (nothing is created unless every check passes):

  ~~~shell
  clasm compute create-launch-template-from-cloud-init-yaml \
    --name "$NAME" --ami AMI --instance-type TYPE --key-pair KEY \
    --security-group SG --subnet SUBNET --iam-instance-profile PROFILE \
    --name-tag "$NAME" --environment test --root-volume-gb DISK_GB "$CI"
  ~~~

- [ ] Launch from it. This starts a billable instance and waits until it runs:

  ~~~shell
  clasm compute create-ec2-instance-from-launch-template "$NAME"
  ~~~

- [ ] Check it:

  ~~~shell
  clasm compute show-instance-detail -text "$NAME"
  ~~~

- [ ] Wait for cloud-init, then expect `status: done`:

  ~~~shell
  aws ssm start-session --target INSTANCE-ID
  cloud-init status --wait --long
  ~~~

- [ ] If it did not finish cleanly, read `/var/log/cloud-init-output.log` and check
      `df -h /`.
- [ ] A refusal exits 2 and names the reason (wrong architecture, missing key pair, a
      profile without SSM). Fix that value and run the same command again.

## Keeping these lists current

Each release, run the lists against a scratch instance, then change the version in the
opening paragraph. `go test .` fails until that version matches `version.go`.
