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

# The same account and region, named so it can be handed to modules that
# must use us-east-1 whatever the default region is. CloudFront only takes
# ACM certificates from us-east-1, so modules/frontend creates its
# certificate with this provider. We are already in us-east-1; the alias
# makes that requirement visible and keeps working if the default moves.
provider "aws" {
  alias   = "us_east_1"
  region  = "us-east-1"
  profile = var.aws_profile

  default_tags {
    tags = {
      app        = "lifemanager"
      managed_by = "terraform"
      env        = "prod"
    }
  }
}
