data "aws_ecr_authorization_token" "destination" {}

resource "aws_ecr_repository" "aws_watch" {
  name                 = "aws-watch"
  image_tag_mutability = "MUTABLE"
  force_delete         = true

  image_scanning_configuration {
    scan_on_push = true
  }

  encryption_configuration {
    encryption_type = "AES256"
  }

  tags = {
    Name = "aws-watch"
  }
}

resource "skopeo2_copy" "image" {
  source_image      = "docker://${var.source_repository}:${var.image_tag}"
  destination_image = "docker://${aws_ecr_repository.aws_watch.repository_url}:${var.image_tag}"

  insecure         = false
  preserve_digests = true
  retries          = 3
  retry_delay      = 10
  keep_image       = true

  depends_on = [aws_ecr_repository.aws_watch]
}

data "aws_ecr_image" "copied" {
  repository_name = aws_ecr_repository.aws_watch.name
  image_tag       = var.image_tag

  depends_on = [skopeo2_copy.image]
}

resource "aws_ecr_lifecycle_policy" "aws_watch" {
  repository = aws_ecr_repository.aws_watch.name

  policy = jsonencode({
    rules = [
      {
        rulePriority = 1
        description  = "Keep the most recent 20 images"
        selection = {
          tagStatus   = "any"
          countType   = "imageCountMoreThan"
          countNumber = 20
        }
        action = {
          type = "expire"
        }
      }
    ]
  })
}

output "aws_watch_ecr_repository_url" {
  description = "Private ECR repository URL for aws-watch"
  value       = aws_ecr_repository.aws_watch.repository_url
}
