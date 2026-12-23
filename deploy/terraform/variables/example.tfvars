# Example values only. These need to be substituted appropriately with your account
aws_account_id            = 123456789012
aws_region                = "us-east-1"
cloudwatch_log_group_name = "CloudTrailManagementEvents"

event_forwarding_enabled  = true
events_cloudtrail_enabled = true

# Create placeholder Secrets Manager secrets that you populate out of band.
create_slack_token_secret     = true
create_discord_webhook_secret = false
create_goalert_secret         = false
create_victorops_secret       = false

# EKS audit log groups must already exist (enable EKS audit control plane logging first).
# eks_cluster_names = ["example-eks"]

s3_config_content = <<EOF
subscribers:
  - id: teamA
    name: Team A
    destinations:
      - type: grafana-oncall
        enabled: true
        webhook-url: http://localhost:8080/integrations/v1/formatted_webhook/ABCDEFGHIJKL1234567890XYZ/
        sources:
          - "iam"
      - type: slack
        enabled: true
        channel-id: AAAAAAAAAAA
        sources:
          - "*"
  - id: teamB
    name: Team B
    destinations:
      - type: slack
        enabled: true
        channel-id: BBBBBBBBBBB
        sources:
          - "*"

EOF
