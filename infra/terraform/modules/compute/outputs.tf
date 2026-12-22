output "instance_id" {
  description = "EC2 instance id, for `aws ssm start-session --target` and the deploy pipeline."
  value       = aws_instance.app.id
}

output "public_ip" {
  description = "The Elastic IP. api.<domain> points here."
  value       = aws_eip.app.public_ip
}

output "ecr_repository_url" {
  description = "ECR repository URL, <account>.dkr.ecr.us-east-1.amazonaws.com/lifemanager-api. Images are pushed as <url>:<git sha>."
  value       = aws_ecr_repository.api.repository_url
}

output "origin_verify_secret" {
  description = "Value CloudFront must send as X-Origin-Verify (ticket 017 passes it to the frontend module)."
  value       = random_password.origin_verify.result
  sensitive   = true
}

output "instance_arn" {
  description = "EC2 instance ARN. The deploy role may send SSM commands to this instance only (ticket 018)."
  value       = aws_instance.app.arn
}

output "ecr_repository_arn" {
  description = "ECR repository ARN. The deploy role may push to this repository only (ticket 018)."
  value       = aws_ecr_repository.api.arn
}

output "role_name" {
  description = "Name of the instance's IAM role. modules/monitoring and modules/backups attach their own policies to it (CloudWatch Logs, the backups bucket)."
  value       = aws_iam_role.app.name
}

output "api_domain" {
  description = "api.<domain>, the Caddy site. scripts/push-host-config.sh passes it to host-config.sh."
  value       = local.api_domain
}
