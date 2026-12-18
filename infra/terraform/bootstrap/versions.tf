# Terraform and provider versions for the bootstrap stack.
#
# This stack has no backend block on purpose: it uses local state
# (terraform.tfstate in this folder, gitignored). It creates the S3 bucket
# that every other stack keeps its state in, so it cannot keep its own state
# there. See docs/runbooks/aws-bootstrap.md, "Chicken and egg".
terraform {
  # 1.10 is the first version with native S3 state locking (use_lockfile),
  # which envs/prod relies on.
  required_version = ">= 1.10"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

provider "aws" {
  # Everything lives in us-east-1. CloudFront certificates must be here
  # anyway, so one region keeps things simple.
  region = "us-east-1"

  # The AWS CLI profile set up with `aws configure sso`.
  profile = var.aws_profile

  # Tags added to every resource this stack creates, so you can tell in the
  # console (and in Cost Explorer) what belongs to the app and that Terraform
  # owns it.
  default_tags {
    tags = {
      app        = "lifemanager"
      managed_by = "terraform"
    }
  }
}
