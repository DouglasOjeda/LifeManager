output "hosted_zone_id" {
  description = "Route 53 hosted zone id for the domain (looked up, owned by bootstrap/)."
  value       = data.aws_route53_zone.main.zone_id
}

output "vpc_id" {
  description = "The VPC id."
  value       = module.network.vpc_id
}

output "public_subnet_ids" {
  description = "Public subnet ids."
  value       = module.network.public_subnet_ids
}

output "private_subnet_ids" {
  description = "Private subnet ids."
  value       = module.network.private_subnet_ids
}

output "app_security_group_id" {
  description = "App server security group id."
  value       = module.network.app_security_group_id
}

output "db_security_group_id" {
  description = "Database security group id."
  value       = module.network.db_security_group_id
}

output "db_address" {
  description = "RDS hostname (DB_HOST). Reachable only from inside the VPC."
  value       = module.database.address
}

output "db_port" {
  description = "RDS port (DB_PORT)."
  value       = module.database.port
}

output "db_name" {
  description = "Database name (DB_NAME)."
  value       = module.database.db_name
}

output "db_secret_arn" {
  description = "Secrets Manager ARN of the RDS managed master password (DB_SECRET_ARN). The ARN is not secret; the value is."
  value       = module.database.master_user_secret_arn
}
