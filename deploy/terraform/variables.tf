variable "aws_account_id" {
  type        = string
  description = "AWS Account ID"
}

variable "aws_region" {
  type        = string
  description = "AWS Region"
}

variable "app_name" {
  type        = string
  description = "Name of the application"
  default     = "aws-watch"
}

variable "cloudwatch_log_group_name" {
  type        = string
  description = "Cloudwatch log group containing cloudtrail events"
}

variable "source_repository" {
  type        = string
  description = "Public ECR repository to copy from, without a tag or the docker:// transport prefix"
  default     = "public.ecr.aws/njohnstone2/aws-watch"
}

variable "image_tag" {
  type        = string
  description = "Tag used for both the source image and the copied image in the private ECR repository; 'latest' tracks the newest published image"
  default     = "latest"
}

variable "lambda_architecture" {
  type        = string
  description = "Lambda architecture; must match the architecture of the source image"
  default     = "x86_64"

  validation {
    condition     = contains(["x86_64", "arm64"], var.lambda_architecture)
    error_message = "lambda_architecture must be either x86_64 or arm64."
  }
}

# Quickstart Modules
## Cloudtrail Management events
variable "enable_monitor_management_events" {
  type        = bool
  description = "Whether the Cloudtrail Management events module should be created"
  default     = false
}

## Region Event Forwarding
variable "event_forwarding_enabled" {
  type        = bool
  description = "Whether the Region event forwarding module should be created"
  default     = false
}

variable "event_forwarding_source_region" {
  type        = string
  description = "The source region for the event forwarding module"
  default     = "us-east-1"
}

variable "event_forwarding_target_region" {
  type        = string
  description = "The target region for the event forwarding module"
  default     = "ap-southeast-2"
}

variable "events_cloudtrail_enabled" {
  type        = bool
  description = "Whether the cloudtrail management event resources should be created"
  default     = false
}

variable "s3_config_filename" {
  type        = string
  description = "S3 filename for aws-watch config"
  default     = "config.yaml"
}

variable "s3_config_content" {
  type        = string
  description = "S3 configuration content for the aws-watch lambda"
}

variable "eks_cluster_names" {
  type        = list(string)
  description = "EKS cluster names whose audit log events should be forwarded to the Lambda"
  default     = []
}

variable "create_slack_token_secret" {
  type        = bool
  description = "Whether Terraform should create the slack_token secret with a placeholder value"
  default     = true
}

variable "create_discord_webhook_secret" {
  type        = bool
  description = "Whether Terraform should create the discord_webhook secret with a placeholder value"
  default     = false
}

variable "create_goalert_secret" {
  type        = bool
  description = "Whether Terraform should create the goalert_token secret with a placeholder value"
  default     = false
}

variable "create_victorops_secret" {
  type        = bool
  description = "Whether Terraform should create the victorops_endpoint secret with a placeholder value"
  default     = false
}
