# AWS Watch

A lambda function that monitors AWS Cloudtrail management events and publishes them to a slack channel

<p align="center">
  <img src="./docs/assets/example_cloudtrail.png" alt="Example Cloudtrail message" />
</p>

## Getting Started
- setup a slack bot to receive the events
- setup cloudtrail management events
- build the lambda function
- deploy to ECR

## Testing locally

`make local` builds the image with ko and replays a CloudWatch Logs event through
the Lambda Runtime Interface Emulator bundled in the image. Uses your ambient AWS credentials (environment variables,
or a profile from `~/.aws`) to fetch the `slack_token` and `slack_channel_id`
secrets, then posts the message to your real Slack channel.

```bash
make local
make local LOCAL_REGION=ap-southeast-2 LOCAL_EVENT=my_event.json
```

The AWS identity needs `secretsmanager:GetSecretValue` on both secrets in the
configured region (`us-east-1` by default). The channel ID is not a secret — it is
kept in Secrets Manager only for convenience today and will move to configuration
later. If `~/.aws` uses an SSO profile, run `aws sso login --profile <name>` on the
host first — the container reuses the cached token from `~/.aws/sso/cache`. The
Slack token value is never logged; the channel ID appears in Debug output.
Add more fixtures as JSON files in `testdata/` using the same shape CloudWatch Logs
sends to Lambda (see `testdata/ec2_sg.json`).

## Deploy to AWS

Terraform is the deployment path; CI builds and publishes the image with ko:

```bash
cd deploy/terraform
terraform init
terraform plan -var-file variables/example.tfvars
```
