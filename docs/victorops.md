# Splunk On-Call (VictorOps) Setup

`aws-watch` can trigger Splunk On-Call (formerly VictorOps) incidents through a
REST integration endpoint. The endpoint URL contains the API key and routing
key, so treat it as a secret and store it in AWS Secrets Manager — not in the
S3 subscriber config.

## Prerequisites

- A Splunk On-Call **REST** integration with a routing key
  (**Settings → Integrations → 3rd Party Integrations → REST**).
- AWS permissions to create a Secrets Manager secret and grant the Lambda
  execution role access to that secret's ARN.

## Steps

1. Copy the **URL to notify** from the REST integration. It includes the API
   key and routing key, e.g.
   `https://alert.victorops.com/integrations/generic/20131114/alert/<api_key>/<routing_key>`.
2. Create the `victorops_endpoint` Secrets Manager secret and populate it with
   the full REST endpoint URL:

   - **Via Terraform (recommended):** set `create_victorops_secret = true` in
     your tfvars. Terraform creates the `victorops_endpoint` secret with a
     placeholder value, scopes the Lambda execution role's
     `secretsmanager:GetSecretValue` permission to its ARN, and ignores
     out-of-band changes to the secret value. Then set the real URL:

     ```bash
     aws secretsmanager put-secret-value --secret-id victorops_endpoint \
       --secret-string 'https://alert.victorops.com/integrations/generic/20131114/alert/<api_key>/<routing_key>'
     ```

   - **Outside Terraform:** create the secret yourself and grant the Lambda
     execution role `secretsmanager:GetSecretValue` on its ARN explicitly; do
     not use wildcard secret ARNs.
4. Add a `victorops` destination to a subscriber in the S3 config
   (`s3_config_content` in your tfvars):

   ```yaml
   subscribers:
     - id: team-a
       name: Team A
       destinations:
         - type: victorops
           enabled: true
           sources: ["*"]
           secret-ref: victorops_endpoint
   ```

   `secret-ref` is required and must name the secret holding the REST endpoint
   URL. The adapter sends `message_type: CRITICAL`, `entity_display_name`,
   `entity_id` (stable dedup ID), `state_message`, and `timestamp`.

Notifications are sent with a short failure timeout and no send retries. Failed
deliveries are logged as `notification_failed` and counted in the
`aws-watch/NotificationFailures` CloudWatch metric, dimensioned by
`DestinationType`.
