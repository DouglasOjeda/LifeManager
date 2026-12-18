# The hosted zone is created and owned by bootstrap/ (with prevent_destroy),
# so prod only looks it up. Never add an aws_route53_zone resource here.
# modules/compute puts api.<domain> in it; modules/frontend adds app.<domain>.
data "aws_route53_zone" "main" {
  name         = var.domain_name
  private_zone = false
}

# VPC, subnets, internet gateway, route tables and security groups.
# See modules/network/README.md.
module "network" {
  source = "../../modules/network"
}

# RDS Postgres in the private subnets, password generated and stored in
# Secrets Manager by RDS. See modules/database/README.md.
module "database" {
  source = "../../modules/database"

  private_subnet_ids   = module.network.private_subnet_ids
  db_security_group_id = module.network.db_security_group_id
}

# ECR, the EC2 app server (Docker, Caddy, the API container), its IAM role,
# SSM parameters and the api.<domain> record. See modules/compute/README.md.
module "compute" {
  source = "../../modules/compute"

  domain_name       = var.domain_name
  zone_id           = data.aws_route53_zone.main.zone_id
  subnet_id         = module.network.public_subnet_ids[0]
  security_group_id = module.network.app_security_group_id
  db_address        = module.database.address
  db_secret_arn     = module.database.master_user_secret_arn
}

# S3 bucket for the built web app, CloudFront at app.<domain> (web from S3,
# /api/* to the API with the origin verify header), its ACM certificate and
# the app.<domain> records. See modules/frontend/README.md.
module "frontend" {
  source = "../../modules/frontend"

  providers = {
    aws           = aws
    aws.us_east_1 = aws.us_east_1
  }

  domain_name          = var.domain_name
  zone_id              = data.aws_route53_zone.main.zone_id
  origin_verify_secret = module.compute.origin_verify_secret
}

# Lets GitHub Actions in this repo, running in the "production"
# environment, assume a deploy role with no stored AWS keys. See
# modules/github_oidc/README.md.
module "github_oidc" {
  source = "../../modules/github_oidc"

  # Exact case, as GitHub shows it. The trust policy compares it exactly.
  # The ids are in the sub claim too (immutable subjects); they never change,
  # even if the repo is renamed.
  github_repository    = "DouglasOjeda/LifeManager"
  github_owner_id      = 134354015
  github_repository_id = 1497067583
  github_environment   = "production"

  ecr_repository_arn          = module.compute.ecr_repository_arn
  instance_arn                = module.compute.instance_arn
  web_bucket_arn              = module.frontend.bucket_arn
  cloudfront_distribution_arn = module.frontend.distribution_arn
}
