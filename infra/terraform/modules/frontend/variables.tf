variable "name" {
  description = "Prefix for resource names (bucket, CloudFront function and policies)."
  type        = string
  default     = "lifemanager"
}

variable "domain_name" {
  description = "The app's domain, for example example.com. The web app is served at app.<domain>; /api/* is forwarded to api.<domain>."
  type        = string
}

variable "zone_id" {
  description = "Route 53 hosted zone id for domain_name (owned by bootstrap/). The app.<domain> and certificate validation records go here."
  type        = string
}

variable "origin_verify_secret" {
  description = "Value CloudFront sends as X-Origin-Verify on every request to the API (module.compute.origin_verify_secret)."
  type        = string
  sensitive   = true
}
