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
