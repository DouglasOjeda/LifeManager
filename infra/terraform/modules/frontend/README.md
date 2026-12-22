# Frontend module

Serves the React PWA from a private S3 bucket through CloudFront at `https://app.<domain>`, and forwards `/api/*` on the same domain to the API on EC2. One domain for both means the session cookie is first party and the browser never needs CORS.

## What it builds

```
                       https://app.<domain>
                                │  A / AAAA alias records
                                ▼
CloudFront distribution  (ACM certificate for app.<domain>, TLS 1.2+, HTTP/2 and 3)
│
├── /api/*   ──► origin "api":  https://api.<domain>  (Caddy on EC2, then the Go API)
│               no caching, all methods, cookies and headers forwarded (not Host),
│               adds X-Origin-Verify: <secret>
│
└── default  ──► origin "s3":   bucket lifemanager-web-<account id>  (private, via OAC)
                cached (CachingOptimized), compressed, http redirected to https,
                function spa-rewrite on viewer request,
                security headers (HSTS, CSP, ...) on the response
```

## Concepts

**S3 bucket.** Holds the built web app: `index.html`, the hashed JS and CSS in `assets/`, the service worker, the manifest and the icons. It is private: public access is blocked at the bucket level, and only our CloudFront distribution may read it. Files are encrypted at rest with S3 managed keys. Versioning is off because every deploy is rebuilt from git, so an old copy has no value.

**CloudFront.** AWS's content delivery network. It has servers ("edge locations") in many cities. A browser connects to the nearest one, which terminates HTTPS, serves the file from its cache if it has it, and otherwise fetches it from an "origin" and keeps a copy. We have two origins: the S3 bucket and the API. `PriceClass_100` limits us to edges in North America and Europe, the cheapest set.

**Origin Access Control (OAC).** How CloudFront proves to S3 who it is. CloudFront signs every request to the bucket (AWS Signature v4), and the bucket policy allows `s3:GetObject` for the CloudFront service only when the request comes from our distribution (`AWS:SourceArn`). Without that condition, any CloudFront distribution in any account could read the bucket. OAC replaces the older Origin Access Identity.

**Behaviors.** Rules that match the request path and say which origin handles it and how. CloudFront checks the ordered behaviors first and falls back to the default.
- `/api/*` goes to the API. Caching is off (`CachingDisabled`), every HTTP method is allowed, and the managed `AllViewerExceptHostHeader` policy forwards cookies, the query string and every header except `Host`. `Host` must be `api.<domain>`, the origin's own name, or Caddy would not recognize the site. Plain HTTP gets a 403 rather than a redirect, because a redirected POST becomes a GET and loses its body.
- Everything else goes to S3, cached at the edge (`CachingOptimized`) and compressed (gzip, brotli). Plain HTTP is redirected to HTTPS.

**ACM certificate.** AWS Certificate Manager gives out free TLS certificates and renews them by itself. CloudFront only accepts certificates from `us-east-1`. We are already in that region, but the module still creates the certificate with a provider named `aws.us_east_1`, so the requirement is visible and does not break if the default region ever changes. To prove we own the domain, ACM asks for a CNAME record with a random name; Terraform creates it in the Route 53 zone and waits for ACM to issue the certificate. The record stays so ACM can renew every year.

**CloudFront Function.** A few lines of JavaScript that run at the edge on every request, before the cache. `spa-rewrite` (`functions/spa_rewrite.js`) handles single page app routing: `/budget` or `/settings/accounts` is not a file in the bucket, it is a route React Router draws in the browser. If the last part of the path has no file extension, the function changes the request to `/index.html`. Paths like `/assets/index-abc.js` pass through. The function is attached to the S3 behavior only.

**Why not "custom error responses" for SPA routing.** The usual shortcut is to tell CloudFront "on 403 or 404, return `/index.html` with 200". That setting applies to the whole distribution, including `/api/*`, so an API 404 (or a 403 from the API) would come back as the HTML page with status 200. The app would then try to read HTML as JSON. The function runs only on the S3 behavior, so API errors reach the browser exactly as the API sent them.

**Origin verify header.** CloudFront adds `X-Origin-Verify: <secret>` to every request it sends to the API, and the API rejects `/api` requests without it. So `api.<domain>` is useless to call directly; everything goes through CloudFront. The secret is generated in `modules/compute` and passed in here. `terraform plan` hides both origin blocks because one of them holds it. The secret is also readable in the CloudFront console by anyone with access to the account; that is fine, since such a person already has everything.

**Security headers.** A response headers policy adds these to every web app response (the API sets its own):

| Header | Value | What it does |
| --- | --- | --- |
| `Strict-Transport-Security` | `max-age=31536000; includeSubDomains` | Browsers use only HTTPS for `app.<domain>` for a year, even if someone types `http://` |
| `X-Content-Type-Options` | `nosniff` | Browsers trust `Content-Type` instead of guessing |
| `Referrer-Policy` | `strict-origin-when-cross-origin` | Other sites see our origin, never full URLs |
| `X-Frame-Options` | `DENY` | The app can never be shown inside a frame (clickjacking) |
| `Content-Security-Policy` | see below | Which sources the page may load from |

The CSP is:

```
default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src 'self';
object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'
```

Scripts, styles, images, fonts, the manifest, the service worker and API calls may only come from our own origin. Inline styles are allowed because React `style` attributes need them; inline scripts are not. The last four directives do not fall back to `default-src`, so they are written out. Ticket 017 tested it against the real build (login, settings, accounts, categories, service worker) and found nothing blocked except one harmless probe:

- **zod checks whether `eval` works.** On load, zod v4 runs `Function("")` once to see if it may compile validators, catches the error, and uses its normal path. Browsers print a CSP warning for it in the console. Nothing breaks. Never add `'unsafe-eval'` to silence it; `z.config({ jitless: true })` at app start would stop the probe.

If a change to the app needs a new source (a font CDN, an analytics script), the CSP blocks it and the browser console says why. Add the source to the policy in `main.tf`; do not loosen `default-src`.

**The installed PWA keeps old headers.** The service worker precaches `index.html` with the headers it had when it was cached, and serves that copy for every app route. A CSP change made only in CloudFront reaches an installed app after the next web deploy changes `index.html` (any rebuild does, since the asset hashes change).

## Caching

- The default behavior uses the managed `CachingOptimized` policy: CloudFront keeps a file up to a day unless the file says otherwise with `Cache-Control`.
- The deploy pipeline (ticket 018) uploads hashed files in `assets/` with a one year `immutable` cache, and everything else (`index.html`, `sw.js`, `registerSW.js`, `manifest.webmanifest`, the icons) with `no-cache`, then invalidates those four paths. New hashed files have new names, so they never need invalidating.
- A plain `aws s3 sync` (as in the checklist below) sets no `Cache-Control`, so after a second manual upload the edge may serve the old `index.html` for up to a day. Invalidate by hand: `aws cloudfront create-invalidation --profile lifemanager --distribution-id $(terraform output -raw cloudfront_distribution_id) --paths '/*'`.
- A path with an extension that is not in the bucket (`/nope.js`) answers 403, not 404. CloudFront may only read objects, not list the bucket, so S3 cannot tell it whether the file exists. That is intentional.

## Not included

- **WAF** (web application firewall: rate limits, bot and exploit rules in front of CloudFront). About $5 a month for the web ACL plus $1 per rule. The API's own login rate limit covers the main risk for now.
- **Access logs.** Considered in ticket 029 and left off: the app and Caddy logs in CloudWatch cover what is needed for now. If CloudFront logs are ever wanted, standard logging (v2) to CloudWatch Logs or S3 is the cheap option.

## Apply checklist

Prerequisite: the API is deployed (016), so `curl -s -o /dev/null -w '%{http_code}\n' https://api.rouglifemanager.com/api/v1/health` prints `403`.

1. Porkbun must point at Route 53, or the certificate validation waits until it times out:
   ```
   dig +short NS rouglifemanager.com     # must list awsdns servers
   ```
2. `cd infra/terraform/envs/prod && terraform plan`, read it, `terraform apply`. The certificate takes a few minutes and the distribution 5 to 15 more; Terraform waits for both.
3. Build and upload the web app by hand (ticket 018 automates this):
   ```
   BUCKET=$(terraform output -raw web_bucket)
   cd ../../../../web && npm ci && npm run build
   aws s3 sync dist "s3://$BUCKET" --profile lifemanager
   ```
4. Check from the laptop:
   ```
   curl -s -o /dev/null -w '%{http_code} %{content_type}\n' https://app.rouglifemanager.com/
   # 200 text/html

   curl -s -o /dev/null -w '%{http_code} %{content_type}\n' https://app.rouglifemanager.com/budget
   # 200 text/html  (the SPA rewrite)

   curl -s https://app.rouglifemanager.com/api/v1/health
   # {"status":"ok"}  (through CloudFront, with the header)

   curl -s -o /dev/null -w '%{http_code}\n' https://api.rouglifemanager.com/api/v1/health
   # 403  (direct, without the header)

   curl -s https://app.rouglifemanager.com/api/v1/nope
   # {"error":{"code":"not_found","message":"not found"}}  (the API's JSON, not index.html)

   curl -sI https://app.rouglifemanager.com/ | grep -i -E 'strict-transport|content-security|x-frame'
   # strict-transport-security: max-age=31536000; includeSubDomains, and the CSP and DENY
   ```
5. Open `https://app.rouglifemanager.com` in a browser, open the developer console, and click through every screen. The only CSP message should be zod's `eval` probe (see above).
6. **Client IP check.** Fail one login on `https://app.rouglifemanager.com` (any email, wrong password). Then:
   ```
   curl -s https://checkip.amazonaws.com                 # your public IP
   aws ssm start-session --profile lifemanager --target $(terraform output -raw instance_id)
   sudo journalctl -u lifemanager | grep 'login failed' | tail -n 1
   ```
   The `ip` in the log line must be your public IP.
   - A CloudFront address (look it up with `whois`, it belongs to Amazon) means the server counts one proxy too few. Everyone behind the same edge would share one rate limit bucket, and a client could pick its own IP. Fix it right away (`prodProxyHops` in `api/internal/platform/server/server.go`).
   - An empty `ip` means it counts one too many.
   - If another proxy is ever added in front of Caddy, change the count.

## Cost

| Item | Monthly |
| --- | --- |
| CloudFront | free at our size (always free tier: 1 TB out, 10 million requests, 2 million function runs) |
| S3 storage and requests | pennies |
| ACM certificate | free |
| Route 53 alias queries to CloudFront | free |
