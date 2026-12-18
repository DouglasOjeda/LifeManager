output "account_id" {
  description = "The AWS account id."
  value       = data.aws_caller_identity.current.account_id
}

output "state_bucket_name" {
  description = "S3 bucket for Terraform state. envs/prod puts this in its backend block."
  value       = aws_s3_bucket.tfstate.bucket
}

output "hosted_zone_id" {
  description = "Route 53 hosted zone id for the domain."
  value       = aws_route53_zone.main.zone_id
}

output "name_servers" {
  description = "Enter these four at Porkbun as the domain's authoritative name servers."
  value       = aws_route53_zone.main.name_servers
}
