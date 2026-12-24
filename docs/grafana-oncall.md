# Grafana Oncall Setup

`aws-watch` sends alerts to Grafana Oncall via a formatted webhook URL. Store
the webhook URL in AWS Secrets Manager and reference it with `secret-ref` so it
is not exposed in the S3 subscriber config.

## Steps

1. In Grafana Oncall, create a **Formatted Webhook** integration for the
   contact point / escalation chain and copy its webhook URL.
2. Store the URL in Secrets Manager (for example `grafana_webhook`):

   ```bash
   aws secretsmanager create-secret --name grafana_webhook \
     --secret-string 'https://<grafana>/integrations/v1/formatted_webhook/<id>/'
   ```

3. Grant the Lambda execution role `secretsmanager:GetSecretValue` on that
   secret's ARN explicitly; do not use wildcard secret ARNs.
4. Add a `grafana-oncall` destination to a subscriber in the S3 config
   (`s3_config_content` in your tfvars):

   ```yaml
   subscribers:
     - id: team-a
       name: Team A
       destinations:
         - type: grafana-oncall
           enabled: true
           sources: ["*"]
           secret-ref: grafana_webhook
   ```

Notifications are sent with a short failure timeout and no send retries. Failed
deliveries are logged as `notification_failed` and counted in the
`aws-watch/NotificationFailures` CloudWatch metric, dimensioned by
`DestinationType`.
