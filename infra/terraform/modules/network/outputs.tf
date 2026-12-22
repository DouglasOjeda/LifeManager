output "vpc_id" {
  description = "The VPC id."
  value       = aws_vpc.main.id
}

output "public_subnet_ids" {
  description = "The two public subnet ids, in AZ order. The EC2 instance goes in the first."
  value       = aws_subnet.public[*].id
}

output "private_subnet_ids" {
  description = "The two private subnet ids, in AZ order. For the RDS subnet group."
  value       = aws_subnet.private[*].id
}

output "app_security_group_id" {
  description = "Security group for the app server (443 from CloudFront, 80 from anywhere, all out)."
  value       = aws_security_group.app.id
}

output "db_security_group_id" {
  description = "Security group for the database (5432 in from the app group only)."
  value       = aws_security_group.db.id
}
