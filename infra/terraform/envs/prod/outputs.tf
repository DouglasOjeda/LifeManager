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

output "instance_id" {
  description = "App server instance id (aws ssm start-session --target <id>; EC2_INSTANCE_ID for the deploy pipeline)."
  value       = module.compute.instance_id
}

output "api_public_ip" {
  description = "Elastic IP of the app server. api.<domain> points here."
  value       = module.compute.public_ip
}

output "ecr_repository_url" {
  description = "ECR repository for the API image (ECR_REPOSITORY_URL for the deploy pipeline)."
  value       = module.compute.ecr_repository_url
}

output "web_bucket" {
  description = "S3 bucket for the built web app (WEB_BUCKET for the deploy pipeline)."
  value       = module.frontend.bucket_name
}

output "cloudfront_distribution_id" {
  description = "CloudFront distribution id (CLOUDFRONT_DISTRIBUTION_ID for the deploy pipeline)."
  value       = module.frontend.distribution_id
}

output "cloudfront_domain_name" {
  description = "CloudFront's own hostname. app.<domain> points here."
  value       = module.frontend.distribution_domain_name
}

output "github_deploy_role_arn" {
  description = "Role GitHub Actions assumes to deploy (AWS_DEPLOY_ROLE_ARN for the deploy pipeline)."
  value       = module.github_oidc.role_arn
}

output "github_deploy_allowed_sub" {
  description = "The one OIDC sub claim the deploy role trusts."
  value       = module.github_oidc.allowed_sub
}

output "api_domain" {
  description = "api.<domain>. modules/compute/scripts/push-host-config.sh reads it."
  value       = module.compute.api_domain
}

output "alerts_topic_arn" {
  description = "SNS topic for alarm emails. Test: aws sns publish --topic-arn <arn> --subject test --message test"
  value       = module.monitoring.alerts_topic_arn
}

output "app_log_group" {
  description = "CloudWatch log group with the app's logs."
  value       = module.monitoring.app_log_group
}

output "backup_bucket" {
  description = "S3 bucket with the weekly pg_dump files, under pg_dump/."
  value       = module.backups.bucket_name
}
