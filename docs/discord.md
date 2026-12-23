# Discord Webhook Setup

`aws-watch` can post CloudTrail and EKS audit notifications to a Discord channel
using an incoming webhook. The webhook URL is a credential: store it in AWS
Secrets Manager, not in the S3 subscriber config.

## Prerequisites

- A Discord channel you can manage.
- AWS Permissions to create a Secrets Manager secret and update the Lambda
  execution role's IAM policy.

## Steps

1. In Discord, open **Server Settings → Integrations → Webhooks → New Webhook**,
   choose the target channel, and copy the webhook URL.
2. Create the `discord_webhook` Secrets Manager secret and populate it with that URL:

   - **Via Terraform (recommended):** set `create_discord_webhook_secret = true`
     in your tfvars. Terraform creates the `discord_webhook` secret with a
     placeholder value, scopes the Lambda execution role's
     `secretsmanager:GetSecretValue` permission to its ARN, and ignores
     out-of-band changes to the secret value. Then set the real URL:

     ```bash
     aws secretsmanager put-secret-value --secret-id discord_webhook \
       --secret-string 'https://discord.com/api/webhooks/<id>/<token>'
     ```

   - **Outside Terraform:** create the secret yourself and grant the Lambda
     execution role `secretsmanager:GetSecretValue` on its ARN explicitly; do
     not use wildcard secret ARNs.
4. Add a `discord` destination to a subscriber in the S3 config
   (`s3_config_content` in your tfvars):

   ```yaml
   subscribers:
     - id: team-a
       name: Team A
       destinations:
         - type: discord
           enabled: true
           sources: ["*"]
           secret-ref: discord_webhook
   ```

   `secret-ref` is required and must name the Secrets Manager secret holding
   the webhook URL. Event-source filters work the same way as for other
   destinations (`"*"`, `"ec2.amazonaws.com"`, `"EKS"`, etc.).

Notifications are sent as a single embed with a short failure timeout and no
send retries. Failed deliveries are logged as `notification_failed` and counted
in the `aws-watch/NotificationFailures` CloudWatch metric, dimensioned by
`DestinationType`.
