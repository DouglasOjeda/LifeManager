output "bucket_name" {
  description = "S3 bucket holding the built web app (WEB_BUCKET for the deploy pipeline)."
  value       = aws_s3_bucket.web.bucket
}

output "distribution_id" {
  description = "CloudFront distribution id, for invalidations (CLOUDFRONT_DISTRIBUTION_ID for the deploy pipeline)."
  value       = aws_cloudfront_distribution.web.id
}

output "distribution_domain_name" {
  description = "CloudFront's own hostname (dxxxx.cloudfront.net). app.<domain> is an alias for it."
  value       = aws_cloudfront_distribution.web.domain_name
}
