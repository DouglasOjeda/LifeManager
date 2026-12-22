variable "aws_profile" {
  description = "AWS CLI profile to run as (from `aws configure sso`)."
  type        = string
  default     = "lifemanager"
}

variable "domain_name" {
  description = "The app's domain. Its Route 53 hosted zone already exists (created by bootstrap/)."
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9-]+(\\.[a-z0-9-]+)+$", var.domain_name))
    error_message = "domain_name must be a bare lowercase domain like example.com, with no scheme, www or trailing dot."
  }
}

variable "alert_email" {
  description = "Where alarm emails go. AWS emails a confirmation link after the first apply; click it or nothing arrives."
  type        = string

  validation {
    condition     = can(regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", var.alert_email))
    error_message = "alert_email must be an email address."
  }
}

variable "enable_health_check" {
  description = "Route 53 health check on https://app.<domain>/api/v1/health with an alarm. About $1.50 to $1.75 a month."
  type        = bool
  default     = true
}
