provider "aws" {
  # Everything lives in us-east-1, same as bootstrap.
  region = "us-east-1"

  # The AWS CLI profile set up with `aws configure sso`.
  profile = var.aws_profile

  # Added to every resource, so the console and Cost Explorer show what
  # belongs to the app, which environment, and that Terraform owns it.
  default_tags {
    tags = {
      app        = "lifemanager"
      managed_by = "terraform"
      env        = "prod"
    }
  }
}
