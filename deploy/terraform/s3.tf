resource "random_string" "uniqueness" {
  length  = 16
  lower   = true
  upper   = true
  special = false
}

resource "aws_s3_bucket" "main" {
  bucket = "aws-watch-${lower(random_string.uniqueness.result)}"

  tags = {
    Name = "aws-watch"
  }
}

resource "aws_s3_bucket_public_access_block" "main" {
  bucket = aws_s3_bucket.main.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_server_side_encryption_configuration" "main" {
  bucket = aws_s3_bucket.main.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

resource "aws_s3_object" "config" {
  bucket  = aws_s3_bucket.main.id
  key     = var.s3_config_filename
  content = var.s3_config_content

  depends_on = [
    aws_s3_bucket_public_access_block.main,
    aws_s3_bucket_server_side_encryption_configuration.main,
  ]
}

output "config_bucket_name" {
  description = "Name of the S3 bucket holding the aws-watch subscriber config"
  value       = aws_s3_bucket.main.id
}