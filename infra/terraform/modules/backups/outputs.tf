output "bucket_name" {
  description = "S3 bucket with the weekly pg_dump files (s3://<bucket>/pg_dump/YYYY-MM-DD.dump)."
  value       = aws_s3_bucket.backups.bucket
}
