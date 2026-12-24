<!-- BEGIN_TF_DOCS -->
## Requirements

| Name | Version |
| ---- | ------- |
| <a name="requirement_terraform"></a> [terraform](#requirement\_terraform) | >= 1.10.0, < 2.0.0 |
| <a name="requirement_aws"></a> [aws](#requirement\_aws) | ~> 6.0 |
| <a name="requirement_skopeo2"></a> [skopeo2](#requirement\_skopeo2) | 1.3.0 |

## Providers

| Name | Version |
| ---- | ------- |
| <a name="provider_aws"></a> [aws](#provider\_aws) | 6.75.0 |
| <a name="provider_random"></a> [random](#provider\_random) | 3.9.1 |
| <a name="provider_skopeo2"></a> [skopeo2](#provider\_skopeo2) | 1.3.0 |

## Modules

| Name | Source | Version |
| ---- | ------ | ------- |
| <a name="module_event_forwarding"></a> [event\_forwarding](#module\_event\_forwarding) | ./modules/event_forwarding | n/a |
| <a name="module_events_cloudtrail"></a> [events\_cloudtrail](#module\_events\_cloudtrail) | ./modules/events_cloudtrail | n/a |

## Resources

| Name | Type |
| ---- | ---- |
| [aws_cloudwatch_log_subscription_filter.cloudtrail_trigger](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/cloudwatch_log_subscription_filter) | resource |
| [aws_cloudwatch_log_subscription_filter.eks_audit](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/cloudwatch_log_subscription_filter) | resource |
| [aws_ecr_lifecycle_policy.aws_watch](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/ecr_lifecycle_policy) | resource |
| [aws_ecr_repository.aws_watch](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/ecr_repository) | resource |
| [aws_iam_policy.read_secrets](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_policy) | resource |
| [aws_iam_policy.s3_config_read](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_policy) | resource |
| [aws_iam_role.execution_role](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_role) | resource |
| [aws_iam_role_policy_attachment.cloudwatch_logs](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_role_policy_attachment) | resource |
| [aws_iam_role_policy_attachment.read_secrets](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_role_policy_attachment) | resource |
| [aws_iam_role_policy_attachment.s3_config_read](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_role_policy_attachment) | resource |
| [aws_lambda_function.main](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/lambda_function) | resource |
| [aws_lambda_permission.cloudtrail_invoke](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/lambda_permission) | resource |
| [aws_lambda_permission.eks_invoke](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/lambda_permission) | resource |
| [aws_s3_bucket.main](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/s3_bucket) | resource |
| [aws_s3_bucket_public_access_block.main](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/s3_bucket_public_access_block) | resource |
| [aws_s3_bucket_server_side_encryption_configuration.main](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/s3_bucket_server_side_encryption_configuration) | resource |
| [aws_s3_object.config](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/s3_object) | resource |
| [aws_secretsmanager_secret.discord_webhook](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/secretsmanager_secret) | resource |
| [aws_secretsmanager_secret.goalert_token](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/secretsmanager_secret) | resource |
| [aws_secretsmanager_secret.slack_token](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/secretsmanager_secret) | resource |
| [aws_secretsmanager_secret.victorops_endpoint](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/secretsmanager_secret) | resource |
| [aws_secretsmanager_secret_version.discord_webhook_value](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/secretsmanager_secret_version) | resource |
| [aws_secretsmanager_secret_version.goalert_token_value](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/secretsmanager_secret_version) | resource |
| [aws_secretsmanager_secret_version.slack_token_value](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/secretsmanager_secret_version) | resource |
| [aws_secretsmanager_secret_version.victorops_endpoint_value](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/secretsmanager_secret_version) | resource |
| [random_string.uniqueness](https://registry.terraform.io/providers/hashicorp/random/latest/docs/resources/string) | resource |
| [skopeo2_copy.image](https://registry.terraform.io/providers/bsquare-corp/skopeo2/1.3.0/docs/resources/copy) | resource |
| [aws_caller_identity.current](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/caller_identity) | data source |
| [aws_ecr_authorization_token.destination](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/ecr_authorization_token) | data source |
| [aws_ecr_image.copied](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/ecr_image) | data source |

## Inputs

| Name | Description | Type | Default | Required |
| ---- | ----------- | ---- | ------- | :------: |
| <a name="input_app_name"></a> [app\_name](#input\_app\_name) | Name of the application | `string` | `"aws-watch"` | no |
| <a name="input_aws_account_id"></a> [aws\_account\_id](#input\_aws\_account\_id) | AWS Account ID | `string` | n/a | yes |
| <a name="input_aws_region"></a> [aws\_region](#input\_aws\_region) | AWS Region | `string` | n/a | yes |
| <a name="input_cloudwatch_log_group_name"></a> [cloudwatch\_log\_group\_name](#input\_cloudwatch\_log\_group\_name) | Cloudwatch log group containing cloudtrail events | `string` | n/a | yes |
| <a name="input_create_discord_webhook_secret"></a> [create\_discord\_webhook\_secret](#input\_create\_discord\_webhook\_secret) | Whether Terraform should create the discord\_webhook secret with a placeholder value | `bool` | `false` | no |
| <a name="input_create_goalert_secret"></a> [create\_goalert\_secret](#input\_create\_goalert\_secret) | Whether Terraform should create the goalert\_token secret with a placeholder value | `bool` | `false` | no |
| <a name="input_create_slack_token_secret"></a> [create\_slack\_token\_secret](#input\_create\_slack\_token\_secret) | Whether Terraform should create the slack\_token secret with a placeholder value | `bool` | `true` | no |
| <a name="input_create_victorops_secret"></a> [create\_victorops\_secret](#input\_create\_victorops\_secret) | Whether Terraform should create the victorops\_endpoint secret with a placeholder value | `bool` | `false` | no |
| <a name="input_eks_cluster_names"></a> [eks\_cluster\_names](#input\_eks\_cluster\_names) | EKS cluster names whose audit log events should be forwarded to the Lambda | `list(string)` | `[]` | no |
| <a name="input_enable_monitor_management_events"></a> [enable\_monitor\_management\_events](#input\_enable\_monitor\_management\_events) | Whether the Cloudtrail Management events module should be created | `bool` | `false` | no |
| <a name="input_event_forwarding_enabled"></a> [event\_forwarding\_enabled](#input\_event\_forwarding\_enabled) | Whether the Region event forwarding module should be created | `bool` | `false` | no |
| <a name="input_event_forwarding_source_region"></a> [event\_forwarding\_source\_region](#input\_event\_forwarding\_source\_region) | The source region for the event forwarding module | `string` | `"us-east-1"` | no |
| <a name="input_event_forwarding_target_region"></a> [event\_forwarding\_target\_region](#input\_event\_forwarding\_target\_region) | The target region for the event forwarding module | `string` | `"ap-southeast-2"` | no |
| <a name="input_events_cloudtrail_enabled"></a> [events\_cloudtrail\_enabled](#input\_events\_cloudtrail\_enabled) | Whether the cloudtrail management event resources should be created | `bool` | `false` | no |
| <a name="input_image_tag"></a> [image\_tag](#input\_image\_tag) | Tag used for both the source image and the copied image in the private ECR repository; 'latest' tracks the newest published image | `string` | `"latest"` | no |
| <a name="input_lambda_architecture"></a> [lambda\_architecture](#input\_lambda\_architecture) | Lambda architecture; must match the architecture of the source image | `string` | `"x86_64"` | no |
| <a name="input_s3_config_content"></a> [s3\_config\_content](#input\_s3\_config\_content) | S3 configuration content for the aws-watch lambda | `string` | n/a | yes |
| <a name="input_s3_config_filename"></a> [s3\_config\_filename](#input\_s3\_config\_filename) | S3 filename for aws-watch config | `string` | `"config.yaml"` | no |
| <a name="input_source_repository"></a> [source\_repository](#input\_source\_repository) | Public ECR repository to copy from, without a tag or the docker:// transport prefix | `string` | `"public.ecr.aws/njohnstone2/aws-watch"` | no |

## Outputs

| Name | Description |
| ---- | ----------- |
| <a name="output_aws_watch_ecr_repository_url"></a> [aws\_watch\_ecr\_repository\_url](#output\_aws\_watch\_ecr\_repository\_url) | Private ECR repository URL for aws-watch |
| <a name="output_config_bucket_name"></a> [config\_bucket\_name](#output\_config\_bucket\_name) | Name of the S3 bucket holding the aws-watch subscriber config |
<!-- END_TF_DOCS -->
