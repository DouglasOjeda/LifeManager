output "identifier" {
  description = "RDS instance identifier (the DBInstanceIdentifier dimension for CloudWatch alarms)."
  value       = aws_db_instance.main.identifier
}

output "address" {
  description = "Hostname of the database (DB_HOST for the app). Only resolvable and reachable from inside the VPC."
  value       = aws_db_instance.main.address
}

output "port" {
  description = "Port Postgres listens on (DB_PORT for the app)."
  value       = aws_db_instance.main.port
}

output "db_name" {
  description = "Name of the app's database (DB_NAME for the app)."
  value       = aws_db_instance.main.db_name
}

output "master_user_secret_arn" {
  description = "ARN of the Secrets Manager secret RDS created for the master user (DB_SECRET_ARN for the app). Holds {\"username\",\"password\"}."
  value       = aws_db_instance.main.master_user_secret[0].secret_arn
}
