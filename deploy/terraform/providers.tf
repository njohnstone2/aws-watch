terraform {
  required_version = ">= 1.10.0, < 2.0.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
    skopeo2 = {
      source  = "bsquare-corp/skopeo2"
      version = "1.3.0"
    }
  }
}

provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      Environment = "Management"
      ManagedBy   = "Terraform"
      Project     = "aws-watch"
    }
  }
}

provider "skopeo2" {
  destination {
    login_username = data.aws_ecr_authorization_token.destination.user_name
    login_password = data.aws_ecr_authorization_token.destination.password
  }
}
