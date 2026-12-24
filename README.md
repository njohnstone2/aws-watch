# AWS Watch

A lambda function that monitors AWS CloudTrail management events and EKS audit events and publishes them to Slack, Discord, Grafana Oncall, GoAlert, or Splunk On-Call (VictorOps) destinations.

<p align="center">
  <img src="./docs/assets/example_cloudtrail.png" alt="Example Cloudtrail message" />
</p>

## Getting Started

Terraform is the only deployment path. CI builds and publishes the container image to
AWS Public ECR, but AWS Lambda cannot pull images from Public ECR directly. Terraform
creates a private `aws-watch` ECR repository, copies the published image into it, and then
creates the Lambda using that private image — all in one `terraform apply`.

1. **Install the prerequisites.** You need Terraform 1.10 or newer and AWS credentials for
   the deployment identity. Terraform installs the AWS and Skopeo2 providers during
   `terraform init`; no Docker, Skopeo CLI, or image-copy scripts are required. Go 1.27.5+,
   [ko](https://ko.build/install/), and Docker are only needed for local replay with
   `make local` or for building images yourself.

2. **Create the Slack bot.** Follow [docs/slack.md](docs/slack.md) to create an app with
   the `chat:write` scope, invite it to a channel, and record the bot token (starts with
   `xoxb-`) and the channel ID.

3. **Configure Terraform.** Copy `deploy/terraform/variables/example.tfvars` and set
   `aws_account_id`, `aws_region`, and `cloudwatch_log_group_name` for your account.
   By default `source_repository` points at the published Public ECR repository
   (`public.ecr.aws/njohnstone2/aws-watch`) and `image_tag` is `latest`, used for both the
   source and the copied private image. The private repository allows tag overwrites, so a
   new upstream `latest` is copied on the next apply. Lambda is pinned to the copied image's
   digest, so it is updated automatically when that digest changes. Set `image_tag` to a
   version tag instead if you want to pin a specific release. `lambda_architecture` defaults
   to `x86_64` and must match the source image. Enable the optional modules as needed:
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
   `*`) in its destination `sources`.
   The handler loads its subscriber list from S3, so `s3_config_content` is required —
   see `deploy/terraform/variables/example.tfvars` for the YAML shape. Channel IDs and
   event-source filters live in this config, not in Secrets Manager.

4. **Provide the Slack token.** By default (`create_slack_token_secret = true`) Terraform
   creates the `slack_token` secret with a placeholder value and ignores later out-of-band
   changes to the secret string. Set the real bot token from step 2 with
   `aws secretsmanager put-secret-value` after applying (or before, if you prefer). Never
   commit the token. Set `create_slack_token_secret = false` if you manage that secret
   outside Terraform.

   Every destination in the S3 config declares `secret-ref`, naming the Secrets Manager
   secret that holds its credential (Slack bot token, Discord webhook URL, Grafana Oncall
   webhook URL, GoAlert integration token, or VictorOps REST endpoint URL). Discord
   webhooks are supported via [docs/discord.md](docs/discord.md): set
   `create_discord_webhook_secret = true` to have Terraform create the `discord_webhook`
   placeholder secret and its scoped IAM grant, then populate it out of band. The same
   pattern applies to GoAlert (`create_goalert_secret`, [docs/goalert.md](docs/goalert.md))
   and Splunk On-Call (`create_victorops_secret`, [docs/victorops.md](docs/victorops.md)).
   Grafana Oncall setup is in [docs/grafana-oncall.md](docs/grafana-oncall.md).

   **Breaking change:** the legacy `notifiers:` config block, `webhook-url` field, and
   implicit `slack_token` default were removed. Migrate to `destinations` with explicit
   `secret-ref` values before upgrading (see `config/example.yaml` and
   `deploy/terraform/variables/example.tfvars`).

5. **Deploy with Terraform.**
   ```bash
   cd deploy/terraform
   terraform init
   terraform apply -var-file variables/<your>.tfvars
   ```
   By default, Terraform stores state locally. To use an S3 remote backend instead, see
   [docs/terraform-backend.md](docs/terraform-backend.md).

   Terraform creates the private `aws-watch` repository (its URL is exported as
   `aws_watch_ecr_repository_url`), copies `source_repository:image_tag` into it under the same
   tag, and resolves the copied image's digest. It then creates the Lambda, its execution role,
   the CloudWatch Logs subscription filter that forwards `Create*`/`Update*`/`Delete*` events,
   and the optional modules you enabled.

   The deployment identity needs `ecr:GetAuthorizationToken` (account-wide), `ecr:DescribeImages`,
   and, on the destination repository, `ecr:BatchCheckLayerAvailability`,
   `ecr:InitiateLayerUpload`, `ecr:UploadLayerPart`, `ecr:CompleteLayerUpload`, and
   `ecr:PutImage`. Lambda pulls the image using a repository policy on `lambda.amazonaws.com`;
   if that policy is not declared explicitly, the deployment identity also needs
   `ecr:GetRepositoryPolicy` and `ecr:SetRepositoryPolicy` so Lambda can add it automatically.
   The Lambda execution role needs no ECR permissions.

   Because `latest` moves, each new upstream publish is copied on the next apply and the
   Lambda is updated to the new digest. `terraform destroy` removes the copied images and the
   private repository (`force_delete = true`), so it is not blocked by remaining images.

6. **Verify.** Run `make local` to replay a sample event through the Lambda Runtime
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
subscriber in the config must list `EKS` (or `*`) in its destination `sources`. More fixtures can
be added as JSON files in `testdata/` using the same shape CloudWatch Logs sends to Lambda.

## Deploy to AWS

Terraform is the deployment path. CI builds and publishes images to AWS Public ECR with ko;
Terraform copies the selected `source_repository:image_tag` into your private ECR and deploys
Lambda from it:

```bash
cd deploy/terraform
terraform init
terraform plan -var-file variables/example.tfvars
```
