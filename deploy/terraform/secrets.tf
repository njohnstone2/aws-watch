resource "aws_secretsmanager_secret" "slack_token" {
  count = var.create_slack_token_secret ? 1 : 0

  name                    = "slack_token"
  description             = "The slack bot token. Starts with xoxb"
  recovery_window_in_days = 0
}

resource "aws_secretsmanager_secret_version" "slack_token_value" {
  count = var.create_slack_token_secret ? 1 : 0

  secret_id     = aws_secretsmanager_secret.slack_token[0].id
  secret_string = "<ENTER_TOKEN>"

  lifecycle {
    ignore_changes = [secret_string]
  }
}

resource "aws_secretsmanager_secret" "discord_webhook" {
  count = var.create_discord_webhook_secret ? 1 : 0

  name                    = "discord_webhook"
  description             = "The Discord webhook URL."
  recovery_window_in_days = 0
}

resource "aws_secretsmanager_secret_version" "discord_webhook_value" {
  count = var.create_discord_webhook_secret ? 1 : 0

  secret_id     = aws_secretsmanager_secret.discord_webhook[0].id
  secret_string = "<ENTER_WEBHOOK_URL>"

  lifecycle {
    ignore_changes = [secret_string]
  }
}

resource "aws_secretsmanager_secret" "goalert_token" {
  count = var.create_goalert_secret ? 1 : 0

  name                    = "goalert_token"
  description             = "The GoAlert generic API integration token"
  recovery_window_in_days = 0
}

resource "aws_secretsmanager_secret_version" "goalert_token_value" {
  count = var.create_goalert_secret ? 1 : 0

  secret_id     = aws_secretsmanager_secret.goalert_token[0].id
  secret_string = "<ENTER_TOKEN>"

  lifecycle {
    ignore_changes = [secret_string]
  }
}

resource "aws_secretsmanager_secret" "victorops_endpoint" {
  count = var.create_victorops_secret ? 1 : 0

  name                    = "victorops_endpoint"
  description             = "The Splunk On-Call (VictorOps) REST endpoint URL"
  recovery_window_in_days = 0
}

resource "aws_secretsmanager_secret_version" "victorops_endpoint_value" {
  count = var.create_victorops_secret ? 1 : 0

  secret_id     = aws_secretsmanager_secret.victorops_endpoint[0].id
  secret_string = "<ENTER_ENDPOINT_URL>"

  lifecycle {
    ignore_changes = [secret_string]
  }
}
