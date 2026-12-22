# Compute module

One small ARM server that runs the API in Docker behind Caddy, the registry its image comes from, the IAM role that lets it read what it needs, its config in Parameter Store, and the `api.<domain>` DNS record. No SSH anywhere.

## What it builds

```
ECR repo "lifemanager-api"  (immutable tags, scan on push, keeps 15 images)
        │ docker pull (deploy.sh)
        ▼
EC2 "lifemanager-app"  t4g.small, Amazon Linux 2023 arm64, 20 GB gp3 encrypted
│  network interface in public subnet a, security group "app" (80, 443 in)
│  Elastic IP on that interface ◄── api.<domain>  A record
│  instance profile "lifemanager-ec2" (IMDSv2 only, hop limit 2)
│
│  docker network "lm"
│  ├── caddy  (caddy.service)        :80, :443 on the host ──► app:8080
│  └── app    (lifemanager.service)  the API image, tag from /opt/lifemanager/current_tag
│      both log to CloudWatch Logs (awslogs driver): /lifemanager/prod/caddy, /lifemanager/prod/app
│
│  /opt/lifemanager/deploy.sh <tag>   pull, migrate, restart, health check
│  /opt/lifemanager/backup.sh         weekly pg_dump to S3 (lifemanager-backup.timer, Sun 3:00 am Central)
│  /opt/lifemanager/host-config.sh    writes the units above; re-run by scripts/push-host-config.sh
│  lifemanager-reboot-if-needed.timer reboots Sun 4:30 am Central only if updates need it
│
SSM Parameter Store /lifemanager/prod/
   origin_verify_secret (SecureString), app_origin, db_host, db_secret_arn, ecr_repo_url
```

## Concepts

**ECR.** A private Docker registry inside the AWS account. CI (ticket 018) builds the API image and pushes it here tagged with the git sha; the server pulls it. Tags are immutable: once `abc123` is pushed, `abc123` always means that exact image, so a deploy or a rollback runs what you think it runs. A lifecycle policy deletes all but the newest 15 images, and every push gets a free scan for known vulnerabilities (results in the ECR console).

**EC2 instance.** A virtual machine. Ours is a `t4g.small`: 2 vCPUs and 2 GB RAM on AWS's own ARM chips (Graviton), which cost less than Intel for the same work. That is why the image is built for `linux/arm64`. The OS is Amazon Linux 2023, AWS's own distribution, which comes with the SSM agent and the AWS CLI already installed. "t" means burstable: it runs at a baseline and saves up credits to go faster in short bursts, which suits an app that is idle most of the day.

**IAM role and instance profile.** The server needs to call AWS (pull images, read the DB secret, read config) but must never hold access keys. Instead it gets a role, `lifemanager-ec2`, and EC2 hands the running machine temporary credentials for it that rotate by themselves. An instance profile is just the wrapper EC2 uses to attach a role. The role can:

| Permission | On | Why |
| --- | --- | --- |
| `AmazonSSMManagedInstanceCore` (AWS managed) | | SSM agent: shell access and deploy commands |
| `AmazonEC2ContainerRegistryReadOnly` (AWS managed) | | Pull images from ECR |
| `secretsmanager:GetSecretValue` | the RDS master user secret only | The app reads the DB password at connect time |
| `ssm:GetParameter`, `ssm:GetParameters` | `parameter/lifemanager/prod/*` | deploy.sh reads the app's config (see the note below) |
| `kms:Decrypt` | via SSM only | Decrypt the SecureString parameter (`aws/ssm` key) |
| `logs:CreateLogStream`, `logs:PutLogEvents` | the two log groups | Docker's awslogs driver and backup.sh (attached by `modules/monitoring`) |
| `s3:PutObject` | `pg_dump/*` in the backups bucket | backup.sh uploads the dump (attached by `modules/backups`) |

**This does not really limit parameter access.** `AmazonSSMManagedInstanceCore` already allows `ssm:GetParameter` and `ssm:GetParameters` on every parameter (`Resource: *`), and IAM permissions add up, so the role can read any parameter in the account. The scoped statement only records what the app needs. That is low risk while this app is the only thing in the account. The real fix is to swap the managed policy for our own copy without those two actions. Ticket 029 left that for later (`docs/BACKLOG.md`): the risk is low today, and a mistake there breaks SSM shell access and deploys.

**IMDSv2.** The instance metadata service at `169.254.169.254` is where software on the instance gets those temporary credentials. Version 1 answered any plain GET, so a bug that makes the app fetch a URL of the attacker's choosing (SSRF) could leak the credentials. Version 2 first requires a PUT to get a session token, which that kind of bug cannot do. We require v2 (`http_tokens = "required"`). The hop limit is 2 because a Docker container is one network hop further from the metadata service than the host; with the default of 1, the app inside its container could not get credentials.

**Elastic IP.** A public IPv4 address that belongs to the account rather than to one instance. `api.<domain>` points at it, so DNS never has to change when the server stops, starts or is replaced. AWS charges for every public IPv4 address, about $3.60 a month.

**Network interface first, then the instance.** The public subnets do not hand out public IPs on their own (`map_public_ip_on_launch = false`) and there is no NAT gateway, so an instance without a public IP cannot reach the internet. If the Elastic IP were attached to the instance after it launched, the first boot script (which installs Docker and pulls images) would race the attachment and sometimes fail. So Terraform creates the network interface, puts the Elastic IP on it, and only then launches the instance with that interface. The public IP is there from the first second. This was option (a) from the 014 review.

**SSM (Systems Manager).** An agent on the instance keeps an outbound connection to AWS. Through it you can open a shell (`aws ssm start-session`) and CI can run commands (`aws ssm send-command`), authorized by IAM and logged in CloudTrail. Nothing listens for it on the instance, which is why port 22 stays closed and there is no SSH key to lose.

**Caddy.** A small web server in front of the app. On first start it gets a free HTTPS certificate for `api.<domain>` from Let's Encrypt (proving control of the domain over port 80) and renews it before it expires. It forwards every request to the app container at `app:8080`. Its certificates live in `/opt/caddy/data` on the host, so a restart reuses them instead of asking Let's Encrypt again (which rate limits repeat requests).

**SSM Parameter Store.** A free key/value store for config, under `/lifemanager/prod/`. The origin verify secret is a SecureString (encrypted with the AWS managed `aws/ssm` key); the rest are plain strings because they are not secret. deploy.sh reads them on every deploy and writes `/opt/lifemanager/app.env`. The DB password is not one of them: it stays in Secrets Manager and the app reads it itself (see `modules/database/README.md`).

**Origin verify secret.** A random 48 character value. CloudFront (ticket 017) adds it to every request it forwards as `X-Origin-Verify`, and the app rejects `/api` requests without it. That stops anyone from skipping CloudFront by calling `api.<domain>` directly. Terraform generates it, so it is in the (encrypted) state file and nowhere else in the repo.

**Client IP.** The login rate limiter counts attempts per client IP, but behind CloudFront and Caddy the TCP connection always comes from Caddy. CloudFront appends the viewer's IP to `X-Forwarded-For`; Caddy is told to trust that header (`trusted_proxies` in the Caddyfile), so it appends the CloudFront edge's IP rather than replacing the header. The app then reads the second entry from the right. Anything a client puts in the header itself ends up further left and is ignored. See `clientIP` in `api/internal/platform/server/server.go`.

## Settings

| Setting | Value | Why |
| --- | --- | --- |
| Instance | `t4g.small` (`instance_type` input) | Cheapest ARM size with comfortable memory for Docker, Caddy and Go |
| AMI | latest AL2023 arm64 at create time | From AWS's public SSM parameter. Later AMIs are ignored (see below) |
| Disk | 20 GB gp3, encrypted | Docker images are small (the API image is about 11 MB) |
| Metadata | IMDSv2 required, hop limit 2 | See above |
| SSH | none | No key pair, port 22 closed. SSM only |
| Updates | `dnf-automatic`, security only, daily | Kernel updates need a reboot: a weekly timer reboots only when `dnf needs-restarting -r` says so |
| Logs | CloudWatch Logs via Docker's `awslogs` driver, non-blocking | Kept 30 days, survive a replacement. See `modules/monitoring` |
| Image repo | `lifemanager-api`, immutable, 15 images kept | |

## First boot (user data) and host-config.sh

`templates/user_data.sh.tftpl` runs once on the first boot. It installs Docker and `dnf-automatic`, copies three scripts to `/opt/lifemanager` (gzipped and base64 encoded, because the plain text would pass EC2's 16 KB user data limit), and runs `host-config.sh`:

- `templates/deploy.sh`: deploys an image (below).
- `templates/backup.sh`: the weekly pg_dump to S3 (below).
- `templates/host-config.sh`: everything else, and safe to run again. It creates the `lm` Docker network, writes the Caddyfile, and writes and enables these systemd units:
  - `caddy.service` runs `caddy:2` with ports 80 and 443, logging to `/lifemanager/prod/caddy`.
  - `lifemanager.service` runs the API image at the tag in `/opt/lifemanager/current_tag`, with `/opt/lifemanager/app.env`, logging to `/lifemanager/prod/app`. Skipped until the first deploy writes that file. `Restart=always` brings the app back if it crashes, and both services start again after a reboot.
  - `lifemanager-backup.timer` and `.service`: `backup.sh` every Sunday at 3:00 am Central. `Persistent=true` runs a missed one at the next boot.
  - `lifemanager-reboot-if-needed.timer` and `.service`: every Sunday at 4:30 am Central, reboot if `dnf needs-restarting -r` says installed updates need it. The API is down for a minute or two when it does.

The first boot output is in `/var/log/cloud-init-output.log`; the last line is `lifemanager user data finished`.

**Logs.** Both containers use Docker's `awslogs` log driver, so their output goes to CloudWatch Logs (`modules/monitoring`). `mode=non-blocking` means the app never waits on CloudWatch to write a line: Docker buffers up to 4 MB and drops the oldest lines past that. `docker run` stays attached, so `journalctl -u lifemanager` still shows the same lines on the server. One thing to know: Docker creates the log stream when a container starts, and if CloudWatch Logs cannot be reached at that moment, the start can fail; systemd retries every 5 seconds.

## Changing the server's scripts (push-host-config.sh)

Terraform ignores user data changes on a running instance (see "Replacing the server"). To roll out an edit to `deploy.sh`, `backup.sh` or `host-config.sh` without replacing the server, run from the laptop:

```
infra/terraform/modules/compute/scripts/push-host-config.sh
```

It reads the instance id, `api_domain` and `ecr_repository_url` from `terraform output` in `envs/prod`, copies the three files to `/opt/lifemanager` over SSM (`aws ssm send-command`), runs `host-config.sh`, and prints its output. Caddy and the app restart (a few seconds of downtime). Ticket 029 used it to move the running server to CloudWatch Logs and add the timers. The repo stays the record: a replacement installs the same files from user data.

## deploy.sh

`sudo /opt/lifemanager/deploy.sh <tag>`:

1. Reads the parameters under `/lifemanager/prod/` and writes `/opt/lifemanager/app.env` (mode 600): `APP_ENV=prod`, `HTTP_ADDR`, `APP_ORIGIN`, `ORIGIN_VERIFY_SECRET`, `DB_SECRET_ARN`, `DB_HOST`, `DB_NAME`, `AWS_REGION`.
2. Logs Docker in to ECR and pulls `<repo>:<tag>`.
3. Runs `server migrate` with the new image. If that fails it stops, and the old app keeps running.
4. Writes the tag to `/opt/lifemanager/current_tag` (mode 644) and restarts `lifemanager.service`.
5. Calls `http://app:8080/api/v1/health` (with the `X-Origin-Verify` header) from a throwaway `curlimages/curl` container on the `lm` network, because the app image has no curl. Exits non zero if it is not healthy within 30 seconds, printing the app's last log lines and the rollback command.

Rollback is the same command with the previous tag (the script prints it).

## backup.sh

`sudo systemctl start lifemanager-backup` runs it now (and waits); `sudo journalctl -u lifemanager-backup -n 50` shows what it printed.

1. Reads `db_host`, `db_secret_arn` and `backup_bucket` from Parameter Store, and the DB user and password from Secrets Manager (the same secret the app uses).
2. Downloads RDS's us-east-1 CA bundle so `pg_dump` checks the server certificate (`sslmode=verify-full`), like the app does.
3. Runs `pg_dump --format=custom` in a `postgres:17` container (same major version as the server). The password is passed by name only, so it never appears in the process list.
4. Checks the file with `pg_restore --list`, then uploads it to `s3://<backup bucket>/pg_dump/YYYY-MM-DD.dump` (date in Central time) and deletes the local copy.
   Each docker step (pull, pg_dump, pg_restore) gets at most 20 minutes (`timeout 20m`). A hung step then fails with exit 124 and the alarm fires, instead of hanging forever without telling anyone.
   After a successful upload it runs `docker image prune -f`. Each week's pull of `postgres:17` can leave last week's image behind untagged, and nothing else deletes those, so they would slowly fill the 20 GB disk. No alarm watches disk space.
5. Writes one JSON line to the app log group, stream `backup`: `backup finished` at INFO, or `backup failed` at ERROR with the step that failed. The `lifemanager-job-failed` alarm emails on the second. It exits non zero on any failure, so `systemctl status lifemanager-backup` shows it failed too.

The timer runs at 3:00 am Central on Sundays. In winter (CST) that is also the start of the RDS maintenance window (Sunday 09:00 UTC). Maintenance is rare (minor version upgrades), but if a dump ever fails then, the alarm says so and the next week's run tries again; run it by hand if you do not want to wait.

## Apply checklist

1. Porkbun must point at Route 53, or Caddy cannot get a certificate:
   ```
   dig +short NS rouglifemanager.com     # must list awsdns servers
   ```
2. `cd infra/terraform/envs/prod && terraform plan`, read it, `terraform apply`.
3. Install the Session Manager plugin once: `brew install --cask session-manager-plugin`.
4. Open a shell on the server and check first boot:
   ```
   aws ssm start-session --profile lifemanager --target $(terraform output -raw instance_id)
   sudo tail -n 5 /var/log/cloud-init-output.log     # ends with "lifemanager user data finished"
   systemctl status caddy                             # active (running)
   ```
   The SSM agent takes a minute or two after boot to register. If `start-session` says the target is not connected, wait and try again.
5. DNS: `dig +short api.rouglifemanager.com` returns `terraform output -raw api_public_ip`.

## Pushing an image and deploying by hand

Until ticket 018 automates it. From the repo root, with Docker running:

```
cd infra/terraform/envs/prod
REPO=$(terraform output -raw ecr_repository_url)
INSTANCE=$(terraform output -raw instance_id)
cd ../../../..

# Log Docker in to ECR (valid 12 hours).
aws ecr get-login-password --profile lifemanager --region us-east-1 \
  | docker login --username AWS --password-stdin "${REPO%%/*}"

# Build for ARM and push, tagged with the commit. Tags are immutable, so a
# tag can only be pushed once; commit first, or add a suffix like -try2.
TAG=$(git rev-parse --short HEAD)
docker buildx build --platform linux/arm64 -t "$REPO:$TAG" --push api

# Deploy on the server.
aws ssm start-session --profile lifemanager --target "$INSTANCE"
sudo /opt/lifemanager/deploy.sh <the tag>
```

Then check from the laptop. The secret is not a root Terraform output (it only goes to ticket 017's module), so read it from Parameter Store:

```
curl -i https://api.rouglifemanager.com/api/v1/health
# 403: no X-Origin-Verify header, so origin verify works

SECRET=$(aws ssm get-parameter --profile lifemanager --region us-east-1 \
  --name /lifemanager/prod/origin_verify_secret --with-decryption \
  --query Parameter.Value --output text)
curl -i -H "X-Origin-Verify: $SECRET" https://api.rouglifemanager.com/api/v1/health
# 200 {"status":"ok"}
```

## On the server

```
sudo journalctl -u lifemanager -f        # app logs (JSON); also in CloudWatch
sudo journalctl -u caddy -f              # Caddy logs, including certificate issues
sudo docker ps                           # caddy and app should both be up
cat /opt/lifemanager/current_tag         # what is deployed (sudo if an old deploy made it root only)
sudo systemctl restart lifemanager       # restart the app on the same tag
systemctl list-timers 'lifemanager-*'    # next backup and reboot check
```

Run `lmctl` with the deployed image and the app's env (for example to create the first user, ticket 019):

```
REPO=$(aws ssm get-parameter --region us-east-1 \
  --name /lifemanager/prod/ecr_repo_url \
  --query Parameter.Value --output text)
TAG=$(sudo cat /opt/lifemanager/current_tag)
IMAGE="$REPO:$TAG"
sudo docker run --rm -it --network lm --env-file /opt/lifemanager/app.env --entrypoint /app/lmctl "$IMAGE" list-users
```

Logs go to CloudWatch Logs (see "Logs" above) and are kept 30 days there.

## Replacing the server

Terraform ignores changes to the AMI and to user data (`lifecycle { ignore_changes = [ami, user_data] }`). Without that, every new Amazon Linux release, or any edit to `user_data.sh.tftpl` or `deploy.sh`, would make the next `apply` destroy and recreate the server without anyone meaning to. To roll out a new AMI or a changed script on purpose:

```
terraform plan  -replace=module.compute.aws_instance.app    # read it: 1 to add, 1 to destroy
terraform apply -replace=module.compute.aws_instance.app
```

What to expect:

- The old instance is terminated first, then the new one boots with the same network interface, so it keeps the same private IP, Elastic IP and DNS name. The API is down for a few minutes.
- The instance id changes. Update `EC2_INSTANCE_ID` in GitHub from `terraform output instance_id` (`docs/runbooks/deploy.md`). The deploy role's policy follows the new instance ARN in the same apply.
- Nothing on the old disk survives: no `current_tag`, no images, no Caddy certificates. Caddy gets a new certificate on boot (fine unless this happens more than 5 times a week). **Run deploy.sh again** with the tag you want, or the API stays down. The data is safe: it is all in RDS. The logs are safe too: they are in CloudWatch.
- The EC2 alarms in `modules/monitoring` follow the new instance id in the same apply.
- Check `/var/log/cloud-init-output.log` on the new instance.

For a change to `deploy.sh`, `backup.sh` or `host-config.sh` alone, `scripts/push-host-config.sh` applies it to the running server without a replacement (above).

## Cost

| Item | Monthly |
| --- | --- |
| t4g.small, on demand | ~$12 |
| Public IPv4 (the Elastic IP) | ~$3.60 |
| 20 GB gp3 | ~$1.60 |
| ECR storage (15 small images) | pennies |
| Parameter Store (standard parameters) | free |
