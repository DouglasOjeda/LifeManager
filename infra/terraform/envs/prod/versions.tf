# Terraform version, provider versions and where state lives for prod.
terraform {
  # 1.10 is the first version with native S3 state locking (use_lockfile).
  required_version = ">= 1.10"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
    # Generates the origin verify secret (modules/compute).
    random = {
      source  = "hashicorp/random"
      version = "~> 3.6"
    }
  }

  # State lives in the bucket bootstrap/ created. use_lockfile writes a small
  # .tflock object next to the state while a command runs, so two applies
  # can never run at the same time. Backend blocks cannot use variables,
  # so the bucket name and profile are written out here.
  backend "s3" {
    bucket       = "lifemanager-tfstate-346057105433"
    key          = "prod/terraform.tfstate"
    region       = "us-east-1"
    use_lockfile = true
    encrypt      = true
    profile      = "lifemanager"
  }
}
