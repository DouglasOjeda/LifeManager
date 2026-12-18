variable "name" {
  description = "Prefix for resource names (the deploy role is <name>-github-deploy)."
  type        = string
  default     = "lifemanager"
}

variable "github_repository" {
  description = "owner/repo allowed to assume the deploy role, in the exact case GitHub shows it. IAM compares the names in the token's sub claim case sensitively."
  type        = string

  validation {
    condition     = can(regex("^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$", var.github_repository))
    error_message = "github_repository must be owner/repo, with no wildcard."
  }
}

variable "github_owner_id" {
  description = "Numeric GitHub id of the repo's owner (gh api repos/<owner>/<repo> -q .owner.id). Part of the sub claim, because the repo uses immutable subjects."
  type        = number
}

variable "github_repository_id" {
  description = "Numeric GitHub id of the repo (gh api repos/<owner>/<repo> -q .id). Part of the sub claim, because the repo uses immutable subjects."
  type        = number
}

variable "github_environment" {
  description = "GitHub environment a job must run in to assume the deploy role."
  type        = string
  default     = "production"

  validation {
    condition     = can(regex("^[A-Za-z0-9._-]+$", var.github_environment))
    error_message = "github_environment must be a plain environment name, with no wildcard."
  }
}

variable "ecr_repository_arn" {
  description = "ARN of the API image repository (module.compute.ecr_repository_arn). The role may push here only."
  type        = string
}

variable "instance_arn" {
  description = "ARN of the app server (module.compute.instance_arn). The role may send SSM commands to it only."
  type        = string
}

variable "web_bucket_arn" {
  description = "ARN of the web app bucket (module.frontend.bucket_arn). The role may list it and write and delete its objects."
  type        = string
}

variable "cloudfront_distribution_arn" {
  description = "ARN of the CloudFront distribution (module.frontend.distribution_arn). The role may create invalidations on it only."
  type        = string
}
