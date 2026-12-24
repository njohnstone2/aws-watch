# GoAlert Setup

`aws-watch` can create GoAlert alerts through the Generic Incoming API. The
integration token is a credential: store it in AWS Secrets Manager, not in the
S3 subscriber config.

## Prerequisites

- A GoAlert service with a **Generic API** integration (in GoAlert:
  **Services → <service> → Integration Keys → Create Generic API Key**).
- AWS permissions to create a Secrets Manager secret and grant the Lambda
  execution role access to that secret's ARN.

## Steps

1. Create the integration key in GoAlert and copy its token value.
2. Create the `goalert_token` Secrets Manager secret and populate it with the
   integration key:

   - **Via Terraform (recommended):** set `create_goalert_secret = true` in your
     tfvars. Terraform creates the `goalert_token` secret with a placeholder
     value, scopes the Lambda execution role's `secretsmanager:GetSecretValue`
     permission to its ARN, and ignores out-of-band changes to the secret value.
     Then set the real token:

     ```bash
     aws secretsmanager put-secret-value --secret-id goalert_token \
       --secret-string '<integration-key>'
     ```

   - **Outside Terraform:** create the secret yourself and grant the Lambda
     execution role `secretsmanager:GetSecretValue` on its ARN explicitly; do
     not use wildcard secret ARNs.
4. Add a `goalert` destination to a subscriber in the S3 config
   (`s3_config_content` in your tfvars):

   ```yaml
   subscribers:
     - id: team-a
       name: Team A
       destinations:
         - type: goalert
           enabled: true
           sources: ["*"]
           url: https://goalert.example.com
           secret-ref: goalert_token
   ```

   `url` is the non-secret GoAlert base URL; the adapter posts to
   `<url>/api/v2/generic/incoming` with `token`, `summary`, `details`, and a
   stable `dedup` key. `secret-ref` is required and must name the secret holding
   the integration token.

Notifications are sent with a short failure timeout and no send retries. Failed
deliveries are logged as `notification_failed` and counted in the
`aws-watch/NotificationFailures` CloudWatch metric, dimensioned by
`DestinationType`.
