output "alerts_topic_arn" {
  description = "SNS topic every alarm publishes to. aws sns publish --topic-arn <arn> --message test sends a test email."
  value       = aws_sns_topic.alerts.arn
}

output "app_log_group" {
  description = "CloudWatch log group with the app's logs (and the backup job's result lines)."
  value       = aws_cloudwatch_log_group.app.name
}

output "caddy_log_group" {
  description = "CloudWatch log group with Caddy's logs."
  value       = aws_cloudwatch_log_group.caddy.name
}
