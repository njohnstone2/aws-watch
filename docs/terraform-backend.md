# Remote S3 Terraform State

By default, Terraform stores state locally in `deploy/terraform/terraform.tfstate`. For shared or production deployments, you can opt in to an S3 remote backend without modifying tracked configuration files.

## Prerequisites

- **Terraform `>= 1.10.0`** (required for native S3 state locking via `use_lockfile = true`, without a DynamoDB table).
- **An existing S3 bucket** for storing Terraform state. State buckets are managed outside this module so `terraform destroy` cannot delete your state.

If you do not already have a state bucket, create and harden one first:

```bash
BUCKET="my-terraform-state-bucket"
REGION="us-east-1"

# Omit --create-bucket-configuration for us-east-1; include LocationConstraint=$REGION for other regions
aws s3api create-bucket --bucket "$BUCKET" --region "$REGION"
aws s3api put-bucket-versioning --bucket "$BUCKET" --versioning-configuration Status=Enabled
aws s3api put-public-access-block --bucket "$BUCKET" \
  --public-access-block-configuration \
  BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true
aws s3api put-bucket-encryption --bucket "$BUCKET" \
  --server-side-encryption-configuration \
  '{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"AES256"}}]}'
```

## Enable the S3 Backend

1. Copy the example override and backend config files (both targets are gitignored):

   ```bash
   cd deploy/terraform
   cp backend_override.tf.example backend_override.tf
   cp variables/example.backend.tfvars variables/backend.tfvars
   ```

2. Edit `deploy/terraform/variables/backend.tfvars` with your bucket name and region.

3. Initialize Terraform with the backend config:

   ```bash
   terraform init -backend-config=variables/backend.tfvars
   ```

   If you already have local state in `terraform.tfstate`, migrate it to S3 when prompted:

   ```bash
   terraform init -backend-config=variables/backend.tfvars -migrate-state
   ```

## Required IAM Permissions

The deployment identity needs the following permissions on the state bucket (in addition to the application permissions):

- `s3:ListBucket` on `arn:aws:s3:::<bucket>`
- `s3:GetObject`, `s3:PutObject` on `arn:aws:s3:::<bucket>/aws-watch/terraform.tfstate`
- `s3:GetObject`, `s3:PutObject`, `s3:DeleteObject` on `arn:aws:s3:::<bucket>/aws-watch/terraform.tfstate.tflock`

## Switching Back to Local State

Remove `deploy/terraform/backend_override.tf` and run:

```bash
terraform init -migrate-state
```
