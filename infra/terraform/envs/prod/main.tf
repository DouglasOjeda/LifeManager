# The hosted zone is created and owned by bootstrap/ (with prevent_destroy),
# so prod only looks it up. Never add an aws_route53_zone resource here.
# Later tickets put the api.<domain> and app.<domain> records in it.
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
