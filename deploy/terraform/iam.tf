data "aws_caller_identity" "current" {}

locals {
  managed_secret_arns = concat(
    var.create_slack_token_secret ? [aws_secretsmanager_secret.slack_token[0].arn] : [],
    var.create_discord_webhook_secret ? [aws_secretsmanager_secret.discord_webhook[0].arn] : [],
    var.create_goalert_secret ? [aws_secretsmanager_secret.goalert_token[0].arn] : [],
    var.create_victorops_secret ? [aws_secretsmanager_secret.victorops_endpoint[0].arn] : []
  )
}

resource "aws_iam_role" "execution_role" {
  name = var.app_name
  path = "/service-role/"

  assume_role_policy = <<EOF
{
    "Version": "2012-10-17",
    "Statement": [
        {
            "Effect": "Allow",
            "Principal": {
                "Service": "lambda.amazonaws.com"
            },
            "Action": "sts:AssumeRole"
        }
    ]
}
EOF
}

resource "aws_iam_policy" "s3_config_read" {
  name        = "${var.app_name}-s3-config-read"
  description = "Grants access to read only the subscriber config object"
  policy      = <<POLICY
 {
     "Version": "2012-10-17",
     "Statement": [
         {
             "Sid": "ReadSubscriberConfigObject",
             "Effect": "Allow",
             "Action": [
                 "s3:GetObject"
             ],
             "Resource": "${aws_s3_bucket.main.arn}/${var.s3_config_filename}"
         }
     ]
 }
 POLICY
}

resource "aws_iam_role_policy_attachment" "s3_config_read" {
  role       = aws_iam_role.execution_role.name
  policy_arn = aws_iam_policy.s3_config_read.arn
}

resource "aws_iam_role_policy_attachment" "cloudwatch_logs" {
  role       = aws_iam_role.execution_role.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole"
}

resource "aws_iam_role_policy_attachment" "read_secrets" {
  count = length(local.managed_secret_arns) > 0 ? 1 : 0

  role       = aws_iam_role.execution_role.name
  policy_arn = aws_iam_policy.read_secrets[0].arn
}

resource "aws_iam_policy" "read_secrets" {
  count = length(local.managed_secret_arns) > 0 ? 1 : 0

  name        = "${var.app_name}-read-secrets"
  description = "Grants access to the aws-watch managed secrets"

  policy = <<POLICY
{
    "Version": "2012-10-17",
    "Statement": [
        {
            "Sid": "ReadManagedSecrets",
            "Effect": "Allow",
            "Action": [
                "secretsmanager:GetSecretValue",
                "secretsmanager:DescribeSecret"
            ],
            "Resource": ${jsonencode(local.managed_secret_arns)}
        }
    ]
}
POLICY
}
