# AWS Watch

A lambda function that monitors AWS Cloudtrail management events and publishes them to a slack channel

<p align="center">
  <img src="./docs/assets/example_cloudtrail.png" alt="Example Cloudtrail message" />
</p>

## Getting Started

Terraform is the only deployment path. CI builds and publishes the container image to
AWS Public ECR, but AWS Lambda cannot pull images from Public ECR directly: you must copy
the image into the private `aws-watch` ECR repository that Terraform creates and point the
Lambda at that repository.

1. **Install the prerequisites.** You need Go 1.27+, AWS CLI v2, Docker,
   [ko](https://ko.build/install/), and Terraform 1.6 or newer. Run `make install-tools`
   to install the additional Go-based development tools (linters, vulncheck,
   terraform-docs) into `bin/`.

2. **Create the Slack bot.** Follow [docs/slack.md](docs/slack.md) to create an app with
   the `chat:write` scope, invite it to a channel, and record the bot token (starts with
   `xoxb-`) and the channel ID.

3. **Configure Terraform.** Copy `deploy/terraform/variables/example.tfvars` and set
   `aws_account_id`, `aws_region`, and `cloudwatch_log_group_name` for your account.
   To use the private ECR repository, set `create_ecr_pullthrough_cache = false`, set
   `image_repo` to `<account>.dkr.ecr.<region>.amazonaws.com/aws-watch`, and set
   `image_tag` to the tag you will push in step 5. Enable the optional modules as needed:
   `events_cloudtrail_enabled = true` creates the multi-region CloudTrail trail and its
   CloudWatch Logs group, and `event_forwarding_enabled = true` forwards events from
   other regions (see [docs/region_event_forwarding.md](docs/region_event_forwarding.md)).
   If you use an existing trail instead, send its management events to a CloudWatch Logs
   group whose name matches `cloudwatch_log_group_name`
   (see [docs/cloudwatch_log_monitoring.md](docs/cloudwatch_log_monitoring.md)).
   To forward EKS audit events, enable audit control plane logging on each cluster first
   (this creates `/aws/eks/<cluster>/cluster`), then list the cluster names in
   `eks_cluster_names`. Terraform adds a subscription filter for mutating audit verbs and
   a scoped Lambda invoke permission per cluster; a subscriber must also list `EKS` (or
   `*`) in its notifier `sources`.
   The handler loads its subscriber list from S3, so `s3_config_content` is required —
   see `deploy/terraform/variables/example.tfvars` for the YAML shape. Channel IDs and
   event-source filters live in this config, not in Secrets Manager.

4. **Provide the Slack token.** Terraform creates only the `slack_token` secret with a
   placeholder value. Set the real bot token from step 2, either locally before applying
   or with `aws secretsmanager put-secret-value` after the secret exists. Never commit the
   token; if you set it out of band, add a
   `lifecycle { ignore_changes = [secret_string] }` rule to the `secret_version` resource
   so later applies do not restore the placeholder.

5. **Create the private repository and copy the image.** Terraform creates the private
   `aws-watch` repository (its URL is also exported as `aws_watch_ecr_repository_url`).
   Create it first, then copy the CI-published image from Public ECR into it:
   ```bash
   cd deploy/terraform
   terraform init
   terraform apply -target=aws_ecr_repository.aws_watch -var-file variables/<your>.tfvars

   aws ecr get-login-password --region us-east-1 | \
     docker login --username AWS --password-stdin public.ecr.aws
   docker pull public.ecr.aws/njohnstone2/aws-watch:<tag>
   aws ecr get-login-password --region <region> | \
     docker login --username AWS --password-stdin <account>.dkr.ecr.<region>.amazonaws.com
   docker tag public.ecr.aws/njohnstone2/aws-watch:<tag> \
     <account>.dkr.ecr.<region>.amazonaws.com/aws-watch:<tag>
   docker push <account>.dkr.ecr.<region>.amazonaws.com/aws-watch:<tag>
   ```
   The private repository is immutable, so each new image needs a new tag (for example a
   `v*` version tag or a git SHA); update `image_tag` in your tfvars to match.

6. **Deploy with Terraform.**
   ```bash
   cd deploy/terraform
   terraform apply -var-file variables/<your>.tfvars
   ```
   This creates the Lambda, its execution role, the CloudWatch Logs subscription filter
   that forwards `Create*`/`Update*`/`Delete*` events, and the optional modules you
   enabled.

7. **Verify.** Run `make local` to replay a sample event through the Lambda Runtime
   Interface Emulator (see [Testing locally](#testing-locally)), then trigger a real
   management event to confirm the message appears in Slack.

## Testing locally

`make local` builds the image with ko and replays an example CloudWatch Logs event through
the Lambda Runtime Interface Emulator bundled in the image. Uses your ambient AWS credentials (environment variables,
or a profile from `~/.aws`) to fetch the `slack_token` secret and read the subscriber config
from S3, then posts messages to the Slack channels configured there.

```bash
make local
make local LOCAL_REGION=ap-southeast-2 LOCAL_EVENT=my_event.json S3_BUCKET_NAME=my-config-bucket
```

The AWS identity needs `secretsmanager:GetSecretValue` on `slack_token` and `s3:GetObject`
on the config object in the configured region (`us-east-1` by default). `S3_BUCKET_NAME`
defaults to the Terraform `config_bucket_name` output and `S3_FILENAME` defaults to
`config.yaml`. Channel IDs come from that config file, not from Secrets Manager.
If `~/.aws` uses an SSO profile, run `aws sso login --profile <name>` on the
host first — the container reuses the cached token from `~/.aws/sso/cache`.
`testdata/ec2_sg.json` is a CloudTrail event; `testdata/eks_audit.json` is an EKS audit event
(`make local LOCAL_EVENT=eks_audit.json`). For the EKS fixture to produce a notification, a
subscriber in the config must list `EKS` (or `*`) in its notifier `sources`. More fixtures can
be added as JSON files in `testdata/` using the same shape CloudWatch Logs sends to Lambda.

## Deploy to AWS

Terraform is the deployment path; CI builds and publishes the image to AWS Public ECR with ko:

```bash
cd deploy/terraform
terraform init
terraform plan -var-file variables/example.tfvars
```
