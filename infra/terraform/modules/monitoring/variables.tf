variable "name" {
  description = "Prefix for resource names (topic, log groups, alarms)."
  type        = string
  default     = "lifemanager"
}

variable "alert_email" {
  description = "Email address that gets alarm emails. AWS sends a confirmation link to it after apply."
  type        = string
}

variable "instance_id" {
  description = "EC2 instance id the EC2 alarms watch (module.compute.instance_id)."
  type        = string
}

variable "instance_role_name" {
  description = "The instance's IAM role (module.compute.role_name). Gets write access to the two log groups."
  type        = string
}

variable "db_instance_identifier" {
  description = "RDS instance identifier the RDS alarms watch (module.database.identifier)."
  type        = string
}

variable "health_check_fqdn" {
  description = "Host name for the Route 53 health check, normally app.<domain>, so the request goes through CloudFront. null turns the health check and its alarm off (saves about $1.50 a month)."
  type        = string
  default     = null
}

variable "log_retention_days" {
  description = "How long CloudWatch keeps app and Caddy logs."
  type        = number
  default     = 30
}
