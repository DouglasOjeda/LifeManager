output "role_arn" {
  description = "ARN of the deploy role (AWS_DEPLOY_ROLE_ARN for the deploy pipeline)."
  value       = aws_iam_role.deploy.arn
}

output "allowed_sub" {
  description = "The one OIDC sub claim the role trusts: repo:<owner>/<repo>:environment:<name>."
  value       = local.allowed_sub
}
