variable "aws_profile" {
  description = "AWS CLI profile to run as (from `aws configure sso`)."
  type        = string
  default     = "lifemanager"
}

variable "alert_email" {
  description = "Email address that receives AWS Budgets alerts."
  type        = string

  validation {
    condition     = can(regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", var.alert_email))
    error_message = "alert_email must be an email address."
  }
}

variable "monthly_budget_usd" {
  description = "Monthly AWS spend, in US dollars, that the budget alerts are measured against."
  type        = number
  default     = 40

  validation {
    condition     = var.monthly_budget_usd > 0
    error_message = "monthly_budget_usd must be greater than 0."
  }
}

variable "domain_name" {
  description = "The app's domain (registered at Porkbun, DNS hosted in Route 53), for example example.com."
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9-]+(\\.[a-z0-9-]+)+$", var.domain_name))
    error_message = "domain_name must be a bare lowercase domain like example.com, with no scheme, www or trailing dot."
  }
}
