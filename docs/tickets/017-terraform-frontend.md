# 017: Terraform: S3 + CloudFront for the web app

**Depends on:** 016
**Phase:** AWS

## Goal

Serve the React PWA from S3 through CloudFront at `https://app.<domain>`, and route `/api/*` on the same domain to the EC2 API. One domain means simple cookies and no CORS.

## Concepts to explain (`infra/terraform/modules/frontend/README.md`)

- **S3 bucket:** stores the built files (`index.html`, JS, CSS, icons). It stays private.
- **CloudFront:** AWS's CDN. Caches files at edge locations near you, terminates HTTPS, and forwards to "origins" (S3 and our API).
- **Origin Access Control (OAC):** lets CloudFront, and only CloudFront, read the private bucket.
- **Behaviors:** path rules. `/api/*` goes to the API with caching off; everything else goes to S3 with caching on.
- **ACM certificate:** free TLS cert. For CloudFront it must be in `us-east-1`. DNS validation proves you own the domain by adding a Route 53 record.
- **CloudFront Function:** tiny JavaScript that runs on each request at the edge. We use it to send app routes like `/budget/transactions` to `index.html` (single page app routing).
- **Why not CloudFront "custom error responses" for SPA routing:** they apply to the whole distribution, so an API 404 JSON would get replaced with `index.html`. The function only runs on the S3 behavior.

## Scope

### `infra/terraform/modules/frontend/`

- S3 bucket `lifemanager-web-<account id>`, block all public access, SSE, versioning off (deploys are reproducible from git).
- `aws_cloudfront_origin_access_control` (sigv4, s3).
- Bucket policy allowing `s3:GetObject` for the CloudFront service principal with `AWS:SourceArn` = the distribution ARN.
- `aws_acm_certificate` `app.<domain>` (DNS validation) + `aws_route53_record` for validation + `aws_acm_certificate_validation`. Use a provider alias in `us-east-1` explicitly even though we are already there, so the intent is clear.
- `aws_cloudfront_function` `spa-rewrite` (runtime `cloudfront-js-2.0`): if the URI has no file extension, rewrite to `/index.html`.
- `aws_cloudfront_distribution`:
  - aliases `app.<domain>`, viewer cert from ACM, `minimum_protocol_version = "TLSv1.2_2021"`, `price_class = "PriceClass_100"`, `http_version = "http2and3"`, `default_root_object = "index.html"`.
  - Origin `s3` (bucket regional domain + OAC).
  - Origin `api`: domain `api.<domain>`, `custom_origin_config { origin_protocol_policy = "https-only", origin_ssl_protocols = ["TLSv1.2"] }`, `custom_header { name = "X-Origin-Verify", value = var.origin_verify_secret }`.
  - Default behavior → `s3`, viewer `redirect-to-https`, managed cache policy `CachingOptimized`, function association `viewer-request` → `spa-rewrite`, compress on.
  - Ordered behavior `/api/*` → `api`, all HTTP methods allowed, managed cache policy `CachingDisabled`, managed origin request policy `AllViewerExceptHostHeader` (forwards cookies, query strings and headers like `Origin`), viewer `https-only`.
  - Response headers policy (custom) on the default behavior: HSTS 1 year include subdomains, `X-Content-Type-Options`, `Referrer-Policy: strict-origin-when-cross-origin`, `X-Frame-Options: DENY`. A strict CSP is nice but easy to break; add `default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src 'self'` and test it.
- `aws_route53_record` `app.<domain>` A and AAAA alias → distribution.
- Outputs: bucket name, distribution id, distribution domain.

Look up managed policy ids with `data "aws_cloudfront_cache_policy"` / `data "aws_cloudfront_origin_request_policy"` by name rather than hardcoding ids.

### Wiring

Pass `origin_verify_secret` from the compute module output into this module in `envs/prod/main.tf`.

## Notes from earlier tickets

- From 013: the domain is registered at Porkbun; the hosted zone comes from `bootstrap/` (look it up with `data "aws_route53_zone"`, never create one here). ACM DNS validation only completes once Porkbun points at the Route 53 name servers (`dig +short NS rouglifemanager.com` shows `awsdns`), otherwise `aws_acm_certificate_validation` hangs until it times out.
- From 016: the secret is `module.compute.origin_verify_secret` (sensitive). Wire it as `origin_verify_secret = module.compute.origin_verify_secret`. It is also in Parameter Store at `/lifemanager/prod/origin_verify_secret`.
- From 016: keep the managed `AllViewerExceptHostHeader` origin request policy for `/api/*`. Forwarding the viewer's `Host` (`app.<domain>`) would not match Caddy's `api.<domain>` site, and Caddy would answer nothing useful.
- From 016: the app takes the client IP from `X-Forwarded-For`, second entry from the right (CloudFront appends the viewer, Caddy appends the CloudFront edge; `prodProxyHops = 2` in `api/internal/platform/server/server.go`). CloudFront adds the header on every origin request whatever the policy, so nothing to configure, but it must be checked once live. Add to the acceptance checks: fail one login on `https://app.<domain>`, then on the server `sudo journalctl -u lifemanager | grep 'login failed'` must show your public IP (`curl -s https://checkip.amazonaws.com`). A CloudFront address means the count is too low (clients can share or dodge rate limits: fix right away); an empty `ip` means it is too high. If another proxy is ever added in front of Caddy, change the count.

## Out of scope

Deploying the files (018). WAF (costs money; mention as later option). Logging.

## Acceptance criteria

- [ ] `fmt`, `validate` pass; `plan` reviewed.
- [ ] After apply and a manual upload of `web/dist` (`aws s3 sync web/dist s3://<bucket>`): `https://app.<domain>` loads, `https://app.<domain>/budget` loads (SPA rewrite), `https://app.<domain>/api/v1/health` returns `{"status":"ok"}` (goes through to EC2 with the header).
- [ ] Hitting `https://api.<domain>/api/v1/health` directly without the header returns 403.
- [ ] A made up `/api/v1/nope` returns the JSON 404 from Go, not `index.html`.
- [ ] Response headers show HSTS on the app.
- [ ] A failed login on `https://app.<domain>` logs your public IP (`sudo journalctl -u lifemanager | grep 'login failed'`), not a CloudFront address and not empty.
