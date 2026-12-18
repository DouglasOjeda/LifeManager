terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
      # CloudFront only accepts ACM certificates from us-east-1, whatever
      # region the rest of the stack is in. The caller passes a provider
      # pinned to us-east-1 as aws.us_east_1 and the certificate uses it.
      configuration_aliases = [aws.us_east_1]
    }
  }
}

data "aws_caller_identity" "current" {}

locals {
  app_domain = "app.${var.domain_name}"
  api_domain = "api.${var.domain_name}"

  # Origin ids, used by the behaviors to pick where a request goes.
  s3_origin_id  = "s3"
  api_origin_id = "api"
}

# ---------------------------------------------------------------------------
# S3: the built web app (private, only CloudFront can read it)
# ---------------------------------------------------------------------------

# The account id keeps the name unique across all of AWS (bucket names are
# global). No versioning: every deploy is rebuilt from git, so old copies
# have no value.
resource "aws_s3_bucket" "web" {
  bucket = "${var.name}-web-${data.aws_caller_identity.current.account_id}"
}

resource "aws_s3_bucket_public_access_block" "web" {
  bucket = aws_s3_bucket.web.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# Objects are owned by the bucket owner and ACLs are off. Access is decided
# by the bucket policy alone.
resource "aws_s3_bucket_ownership_controls" "web" {
  bucket = aws_s3_bucket.web.id

  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

# SSE-S3 (keys managed by S3). SSE-KMS would need a key policy that lets
# CloudFront decrypt, for no real gain on public web files.
resource "aws_s3_bucket_server_side_encryption_configuration" "web" {
  bucket = aws_s3_bucket.web.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# Origin Access Control: CloudFront signs its requests to S3 (SigV4), and
# the bucket policy below lets in signed requests from this distribution
# only.
resource "aws_cloudfront_origin_access_control" "web" {
  name                              = "${var.name}-web"
  description                       = "CloudFront reads the ${var.name} web bucket."
  origin_access_control_origin_type = "s3"
  signing_behavior                  = "always"
  signing_protocol                  = "sigv4"
}

data "aws_iam_policy_document" "web_bucket" {
  statement {
    sid       = "CloudFrontReadsWebApp"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.web.arn}/*"]

    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }

    # The service principal is every CloudFront distribution in the world.
    # This condition narrows it to ours.
    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [aws_cloudfront_distribution.web.arn]
    }
  }
}

resource "aws_s3_bucket_policy" "web" {
  bucket = aws_s3_bucket.web.id
  policy = data.aws_iam_policy_document.web_bucket.json

  # S3 sometimes refuses two settings changed on one bucket at the same
  # moment ("conflicting conditional operation"). Ordering them avoids a
  # flaky first apply.
  depends_on = [aws_s3_bucket_public_access_block.web]
}

# ---------------------------------------------------------------------------
# ACM certificate for app.<domain> (us-east-1, DNS validation)
# ---------------------------------------------------------------------------

resource "aws_acm_certificate" "app" {
  provider = aws.us_east_1

  domain_name       = local.app_domain
  validation_method = "DNS"

  # If the certificate ever has to be replaced, make the new one before
  # deleting the old, so the distribution always has a valid certificate.
  lifecycle {
    create_before_destroy = true
  }
}

# ACM asks for a CNAME record with a random name and value. Creating it in
# our Route 53 zone proves we control the domain. ACM keeps checking it to
# renew the certificate every year, so the record stays.
resource "aws_route53_record" "cert_validation" {
  for_each = {
    for o in aws_acm_certificate.app.domain_validation_options : o.domain_name => {
      name   = o.resource_record_name
      type   = o.resource_record_type
      record = o.resource_record_value
    }
  }

  zone_id = var.zone_id
  name    = each.value.name
  type    = each.value.type
  ttl     = 300
  records = [each.value.record]
}

# Waits until ACM has seen the record and issued the certificate (usually a
# few minutes). It hangs if the domain's name servers at the registrar do
# not point at Route 53.
resource "aws_acm_certificate_validation" "app" {
  provider = aws.us_east_1

  certificate_arn         = aws_acm_certificate.app.arn
  validation_record_fqdns = [for r in aws_route53_record.cert_validation : r.fqdn]
}

# ---------------------------------------------------------------------------
# CloudFront
# ---------------------------------------------------------------------------

# Single page app routing for the S3 behavior: app routes get index.html.
# See functions/spa_rewrite.js.
resource "aws_cloudfront_function" "spa_rewrite" {
  name    = "${var.name}-spa-rewrite"
  runtime = "cloudfront-js-2.0"
  comment = "Rewrite app routes (no file extension) to /index.html."
  publish = true
  code    = file("${path.module}/functions/spa_rewrite.js")
}

# AWS managed policies, looked up by name so no ids are hardcoded.
data "aws_cloudfront_cache_policy" "caching_optimized" {
  name = "Managed-CachingOptimized"
}

data "aws_cloudfront_cache_policy" "caching_disabled" {
  name = "Managed-CachingDisabled"
}

# Forwards every viewer header (cookies, Origin, ...), and the query string,
# except Host. The API origin must get Host: api.<domain> to match Caddy's
# site and certificate, which CloudFront sets from the origin domain.
data "aws_cloudfront_origin_request_policy" "all_viewer_except_host" {
  name = "Managed-AllViewerExceptHostHeader"
}

# Security headers on the web app's responses.
resource "aws_cloudfront_response_headers_policy" "security" {
  name    = "${var.name}-security-headers"
  comment = "HSTS, CSP and friends for the ${var.name} web app."

  security_headers_config {
    # Browsers remember for a year to only ever use HTTPS for app.<domain>.
    strict_transport_security {
      access_control_max_age_sec = 31536000
      include_subdomains         = true
      override                   = true
    }

    # Do not guess a file's type; trust Content-Type.
    content_type_options {
      override = true
    }

    # Other sites see only our origin, never full URLs.
    referrer_policy {
      referrer_policy = "strict-origin-when-cross-origin"
      override        = true
    }

    # Never shown inside a frame (clickjacking). frame-ancestors in the CSP
    # says the same to newer browsers.
    frame_options {
      frame_option = "DENY"
      override     = true
    }

    # Only our own scripts, styles, images and API. 'unsafe-inline' for
    # styles because React style attributes need it; scripts get no such
    # exception. The last four directives do not fall back to default-src,
    # so they are spelled out.
    content_security_policy {
      content_security_policy = join("; ", [
        "default-src 'self'",
        "img-src 'self' data:",
        "style-src 'self' 'unsafe-inline'",
        "connect-src 'self'",
        "object-src 'none'",
        "base-uri 'self'",
        "form-action 'self'",
        "frame-ancestors 'none'",
      ])
      override = true
    }
  }
}

resource "aws_cloudfront_distribution" "web" {
  comment             = "${var.name} web app and API at ${local.app_domain}"
  enabled             = true
  aliases             = [local.app_domain]
  default_root_object = "index.html"
  is_ipv6_enabled     = true
  http_version        = "http2and3"

  # Edge locations in North America and Europe only: the cheapest class,
  # and the only users are in the US.
  price_class = "PriceClass_100"

  # --- Origins ---------------------------------------------------------------

  origin {
    origin_id                = local.s3_origin_id
    domain_name              = aws_s3_bucket.web.bucket_regional_domain_name
    origin_access_control_id = aws_cloudfront_origin_access_control.web.id
  }

  # The Go API on EC2, behind Caddy, which has its own Let's Encrypt
  # certificate for api.<domain>. CloudFront checks that certificate.
  origin {
    origin_id   = local.api_origin_id
    domain_name = local.api_domain

    custom_origin_config {
      http_port              = 80
      https_port             = 443
      origin_protocol_policy = "https-only"
      origin_ssl_protocols   = ["TLSv1.2"]
    }

    # Proves to the API that the request came through CloudFront. The app
    # rejects /api requests without it (403).
    custom_header {
      name  = "X-Origin-Verify"
      value = var.origin_verify_secret
    }
  }

  # --- Behaviors -------------------------------------------------------------

  # /api/* goes to the API, never cached, every method, cookies and headers
  # forwarded. No SPA function here, so API errors reach the browser as is.
  ordered_cache_behavior {
    path_pattern     = "/api/*"
    target_origin_id = local.api_origin_id

    allowed_methods = ["GET", "HEAD", "OPTIONS", "PUT", "POST", "PATCH", "DELETE"]
    cached_methods  = ["GET", "HEAD"]

    cache_policy_id          = data.aws_cloudfront_cache_policy.caching_disabled.id
    origin_request_policy_id = data.aws_cloudfront_origin_request_policy.all_viewer_except_host.id

    # Plain HTTP gets a 403 instead of a redirect: a redirected POST would
    # turn into a GET and lose its body.
    viewer_protocol_policy = "https-only"
  }

  # Everything else is the web app from S3, cached at the edge.
  default_cache_behavior {
    target_origin_id = local.s3_origin_id

    allowed_methods = ["GET", "HEAD"]
    cached_methods  = ["GET", "HEAD"]

    cache_policy_id            = data.aws_cloudfront_cache_policy.caching_optimized.id
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security.id

    viewer_protocol_policy = "redirect-to-https"
    compress               = true

    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.spa_rewrite.arn
    }
  }

  # --- TLS and the rest ----------------------------------------------------

  viewer_certificate {
    # From the validation resource, not the certificate, so CloudFront is
    # only created once the certificate is issued.
    acm_certificate_arn      = aws_acm_certificate_validation.app.certificate_arn
    ssl_support_method       = "sni-only"
    minimum_protocol_version = "TLSv1.2_2021"
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }
}

# ---------------------------------------------------------------------------
# DNS: app.<domain> -> the distribution
# ---------------------------------------------------------------------------

# Alias records point straight at CloudFront (free queries, no CNAME at
# lookup time). AAAA because the distribution serves IPv6 too.
resource "aws_route53_record" "app" {
  for_each = toset(["A", "AAAA"])

  zone_id = var.zone_id
  name    = local.app_domain
  type    = each.key

  alias {
    name                   = aws_cloudfront_distribution.web.domain_name
    zone_id                = aws_cloudfront_distribution.web.hosted_zone_id
    evaluate_target_health = false
  }
}
