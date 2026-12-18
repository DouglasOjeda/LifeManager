# 016: Terraform: ECR, EC2, Caddy, IAM

**Depends on:** 015
**Phase:** AWS

## Goal

A container registry, a Docker image of the API, and one EC2 instance that runs the API container behind Caddy (for HTTPS), with a deploy script that later tickets call. No SSH anywhere.

## Concepts to explain (`infra/terraform/modules/compute/README.md`)

- **ECR:** private Docker registry in your account. CI pushes images, EC2 pulls them.
- **EC2 instance:** a virtual machine. We use `t4g.small` (ARM Graviton, cheaper per performance) running Amazon Linux 2023.
- **IAM instance profile / role:** gives the EC2 machine its own temporary AWS credentials so the app can read the DB secret and pull images without any keys stored on disk.
- **IMDSv2:** the metadata service the instance uses to get those credentials. We require v2 (token based, protects against SSRF). Hop limit 2 so containers on the instance can reach it.
- **Elastic IP:** a fixed public IP, so DNS for `api.<domain>` does not change when the instance restarts.
- **SSM (Systems Manager):** an agent on the instance that lets you open a shell (`aws ssm start-session`) and lets CI run deploy commands, all over AWS APIs with IAM permissions. That is why port 22 stays closed.
- **Caddy:** a small web server that gets and renews a Let's Encrypt HTTPS certificate automatically and forwards requests to the Go container.
- **SSM Parameter Store:** free key/value store for config. We keep non database config there (origin verify secret, app origin).

## Scope

### Dockerfile `api/Dockerfile`

Multi stage, cross compiled so CI does not need ARM emulation:
```dockerfile
FROM --platform=$BUILDPLATFORM golang:<version>-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/lmctl ./cmd/lmctl

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /out/lmctl /app/
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/app/server"]
```
Add a `.dockerignore`. Makefile target `docker-build` builds `linux/arm64` locally with buildx.

### Terraform `infra/terraform/modules/compute/`

- `aws_ecr_repository` `lifemanager-api`, `image_tag_mutability = "IMMUTABLE"`, scan on push, lifecycle policy keeping the last 15 images.
- IAM role for EC2 with:
  - managed `AmazonSSMManagedInstanceCore`
  - managed `AmazonEC2ContainerRegistryReadOnly`
  - inline: `secretsmanager:GetSecretValue` on the RDS secret ARN only; `ssm:GetParameter(s)` on `arn:...:parameter/lifemanager/prod/*`; `kms:Decrypt` for the AWS managed SSM key.
- `random_password` (length 48, no special chars) for the origin verify secret. Store in `aws_ssm_parameter` `/lifemanager/prod/origin_verify_secret` (SecureString). Output it as sensitive so 017 can pass it to CloudFront.
- `aws_ssm_parameter` for `/lifemanager/prod/app_origin` = `https://app.<domain>`, `/lifemanager/prod/db_host`, `/lifemanager/prod/db_secret_arn`, `/lifemanager/prod/ecr_repo_url`.
- `data "aws_ssm_parameter"` for the latest AL2023 ARM AMI: `/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-arm64`.
- `aws_instance`: `t4g.small`, first public subnet, app security group, instance profile, `metadata_options { http_tokens = "required", http_put_response_hop_limit = 2 }`, root volume gp3 20 GB encrypted, no key pair. `lifecycle { ignore_changes = [ami, user_data] }` so a new AMI or script edit does not silently replace the server (document how to roll it on purpose with `terraform apply -replace`).
- `aws_eip` attached to the instance.
- `aws_route53_record` `api.<domain>` A → EIP (look up the hosted zone with `data "aws_route53_zone"`).
- `user_data` (cloud init shell script, in `templates/user_data.sh.tftpl`):
  1. `dnf install -y docker`, enable and start docker. Enable `dnf-automatic` for security updates.
  2. Create docker network `lm`.
  3. Write `/opt/lifemanager/Caddyfile`:
     ```
     api.<domain> {
       reverse_proxy app:8080
     }
     ```
  4. Create systemd unit `caddy.service` running `caddy:2` on network `lm`, ports 80 and 443, volumes for Caddyfile and `/opt/caddy/data` (keeps certs across restarts, avoids Let's Encrypt rate limits).
  5. Write `/opt/lifemanager/deploy.sh` (below) and make it executable.
  6. Create systemd unit `lifemanager.service` that runs `docker run --rm --name app --network lm --env-file /opt/lifemanager/app.env <image>` where the image tag comes from `/opt/lifemanager/current_tag`. `Restart=always`.
- Outputs: instance id, EIP, ECR repo url.

### `deploy.sh <tag>` (on the instance)

```
set -euo pipefail
1. Read SSM params under /lifemanager/prod/ and write /opt/lifemanager/app.env (chmod 600):
   APP_ENV=prod, HTTP_ADDR=:8080, APP_ORIGIN, ORIGIN_VERIFY_SECRET, DB_SECRET_ARN, DB_HOST, DB_NAME=lifemanager, AWS_REGION=us-east-1
2. aws ecr get-login-password | docker login ...
3. docker pull <repo>:<tag>
4. docker run --rm --network lm --env-file app.env <repo>:<tag> migrate   (stop here if it fails)
5. echo <tag> > /opt/lifemanager/current_tag; systemctl restart lifemanager
6. Poll health up to 30s with a throwaway curl container on the same network (the app image is distroless and has no curl):
   docker run --rm --network lm curlimages/curl -fsS -H "X-Origin-Verify: $ORIGIN_VERIFY_SECRET" http://app:8080/api/v1/health
   Exit non zero if it never turns healthy.
```
Note: the health check sends the `X-Origin-Verify` header rather than exempting `/api/v1/health` from `OriginVerify`. Simpler, no exemption logic.

### App change

Make sure `ORIGIN_VERIFY_SECRET` is enforced in prod (from 003) and that the server trusts `X-Forwarded-For` only from Caddy for the real client IP (used by the login rate limiter).

Notes from earlier tickets:

- **Network (014).** Put the instance in `module.network.public_subnet_ids[0]` with `module.network.app_security_group_id`. The `api.<domain>` record goes in `data.aws_route53_zone.main` (already in `envs/prod/main.tf`).
- **No internet at first boot (014 review).** Public subnets have `map_public_ip_on_launch = false` and there is no NAT, so the instance has no route out until the Elastic IP is attached. A plain `aws_eip` with `instance = ...` attaches only after the instance exists, while user data is already running, so `dnf install`, the Docker install and the first ECR pull can fail at random. Pick one and say which in the PR: (a) create an `aws_network_interface` in the subnet and the `aws_eip` on that interface first, then launch the instance with that interface (`network_interface { device_index = 0 }`), so the public IP is there before boot; or (b) start user data with a loop that waits (with a timeout) until it can reach the internet. (a) is cleaner. Either way, test by replacing the instance once and checking `/var/log/cloud-init-output.log` shows every step succeeded.
- **Prod config enforcement is done** (003): with `APP_ENV=prod` the server refuses to start without `APP_ORIGIN` or `ORIGIN_VERIFY_SECRET`.
- **Client IP still needs this ticket.** `internal/platform/server/server.go` uses chi `middleware.ClientIPFromRemoteAddr`, which in prod would be Caddy's address for every request (one rate limit bucket for everyone). Check which headers actually reach Go through CloudFront and Caddy, then switch to `middleware.ClientIPFromXFFTrustedProxies(n)` or `middleware.ClientIPFromHeader(...)` accordingly. Never go back to `middleware.RealIP` (spoofable). Add a unit test for the chosen setup.
- **`DATABASE_URL` gap: closed by 015.** `config.Load` no longer needs `DATABASE_URL` when `DB_SECRET_ARN` is set; it then needs `DB_HOST` and `DB_NAME` (`DB_PORT` defaults to 5432). The app reads the secret itself at connect time and refetches after a rotation, so `deploy.sh` must NOT read the secret or write a `DATABASE_URL` (a password baked into `app.env` would break 7 days later). Values come from `terraform output db_secret_arn`, `db_address`, `db_port`, `db_name` (module outputs `module.database.master_user_secret_arn`, `address`, `port`, `db_name`). `AWS_REGION` is optional for the app (the region is parsed from the ARN) but harmless.
- **IAM for the secret (015).** `secretsmanager:GetSecretValue` on `module.database.master_user_secret_arn` is all the app needs. The RDS secret is encrypted with the AWS managed `aws/secretsmanager` key, which needs no extra `kms:Decrypt` statement for a role in the same account; only add one if `master_user_secret_kms_key_id` is ever set to a customer key.
- **TLS to RDS (015).** The app connects with `sslmode=verify-full` against the RDS us-east-1 roots embedded in the binary, so no CA bundle needs to be installed on the instance or mounted into the container. The bundle is `api/internal/platform/db/certs/rds-us-east-1-bundle.pem` (`go:embed`), so a `.dockerignore` must not exclude `*.pem` or the build fails. `lmctl` and `server migrate` run inside the container with the same env and work the same way.
- **DNS delegation (013).** The hosted zone for `rouglifemanager.com` comes from `bootstrap/` and the domain is registered at Porkbun. Caddy only gets a Let's Encrypt cert if Porkbun points at the Route 53 name servers, so check `dig +short NS rouglifemanager.com` shows `awsdns` servers before the acceptance checks.

## Out of scope

Load balancer, autoscaling, Fargate, CloudWatch log shipping (029).

## Acceptance criteria

- [ ] `make docker-build` produces an arm64 image; `docker run` of it locally with `DATABASE_URL` serves health.
- [ ] `fmt`, `validate` pass; `plan` reviewed by Douglas.
- [ ] After apply: `aws ssm start-session --target <id>` opens a shell; `systemctl status caddy` is active; `dig api.<domain>` returns the EIP.
- [ ] Manually pushing an image (commands documented in README) and running `sudo /opt/lifemanager/deploy.sh <tag>` gives a healthy app; `curl https://api.<domain>/api/v1/health` returns 403 without the header (origin verify works) and 200 with it.

## Cost note

t4g.small ~$12/month, Elastic IP / public IPv4 ~$3.60/month, ECR storage pennies.
