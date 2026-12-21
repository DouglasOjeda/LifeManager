# 029: Ops hardening: backups, logs, alarms

**Depends on:** 019
**Phase:** Hardening

## Goal

Make sure that if something breaks, Douglas finds out, can see why, and does not lose data. Can be done any time after 019; doing it before real data piles up is wise.

## Concepts to explain (`docs/runbooks/operations.md`, extend it)

- **CloudWatch Logs:** central place for logs, searchable from the console, with a retention period so it does not grow forever.
- **CloudWatch alarms + SNS:** an alarm watches a metric; SNS sends the email.
- **EC2 auto recovery:** if the underlying hardware fails a status check, AWS moves the instance to healthy hardware, keeping the same IP and disk.
- **RDS backups vs a separate dump:** RDS backups live in the same account and are deleted with the instance after the retention window (except the final snapshot). A weekly `pg_dump` to S3 is a second, independent copy you can restore anywhere, even locally.

## Scope

### Terraform

1. `aws_sns_topic` `lifemanager-alerts` + email subscription to `var.alert_email` (Douglas confirms the email).
2. `aws_cloudwatch_log_group` `/lifemanager/prod/app` and `/lifemanager/prod/caddy`, retention 30 days. Grant the EC2 role `logs:CreateLogStream` and `logs:PutLogEvents` on them.
3. Change the systemd units (user_data template and a one off script to apply on the running instance, since `user_data` changes are ignored) to use Docker's `awslogs` log driver with those groups.
4. Alarms → SNS:
   - EC2 `StatusCheckFailed_System` → alarm action `arn:aws:automate:us-east-1:ec2:recover`, plus email.
   - EC2 `StatusCheckFailed_Instance` for 5 minutes → email.
   - EC2 CPU > 80% for 15 minutes → email.
   - RDS `FreeStorageSpace` < 2 GB → email.
   - RDS `CPUUtilization` > 80% for 15 minutes → email.
   - Metric filter on the app log group for `"level":"ERROR"` → alarm if more than 5 in 5 minutes → email.
5. Optional (decide in the PR, explain cost about $0.50 to $1/month): Route 53 health check on `https://app.<domain>/api/v1/health` with an alarm. Note: it must send the request through CloudFront so the origin header is added.
6. S3 bucket `lifemanager-backups-<account id>`: private, SSE, versioning, lifecycle to Glacier Instant Retrieval after 30 days and delete after 365.
7. EC2 role: `s3:PutObject` on that bucket only.

### Weekly logical backup

- systemd timer on the instance (weekly, Sunday 3am Central) runs a script that does `pg_dump --format=custom` using the `postgres:17` image with credentials from Secrets Manager, and uploads to `s3://lifemanager-backups-.../pg_dump/YYYY-MM-DD.dump`.
- Exits non zero on failure and logs to CloudWatch so the error metric filter catches it.

### Restore drill (must actually be done once)

Runbook section "Restore from backup" with two procedures, and Douglas runs procedure B once and records the date in the runbook:
- A: RDS point in time restore to a new instance (console steps, then point the app at it by updating the SSM param and redeploying).
- B: download the latest dump and restore into local docker Postgres: `pg_restore --no-owner -d lifemanager latest.dump`, then run the app locally against it and log in.

## Notes from earlier tickets

- From 014 review: limit port 443 on the `app` security group to CloudFront only, using the AWS managed prefix list `com.amazonaws.global.cloudfront.origin-facing` (look it up with `data "aws_ec2_managed_prefix_list"`) in place of the two `0.0.0.0/0` and `::/0` rules for 443. Things to know: that prefix list counts as about 55 rules toward the default limit of 60 per security group, so check the total; port 80 must stay open to everyone because Let's Encrypt validates over HTTP from addresses it does not publish; after the change `curl https://api.<domain>` from a laptop stops working, which is expected (deploy health checks run inside the instance on the `lm` docker network, so they are not affected). The `X-Origin-Verify` header stays as the second layer.
- From 014: each VPC gets a `default` security group that allows all traffic between its members. Nothing uses it, but bring it under Terraform with `aws_default_security_group` and no rules so it allows nothing, in case something is ever launched without a group.
- From 015: for restore procedure A, the new instance needs the same subnet group (`lifemanager`), parameter group (`lifemanager-postgres17`) and `db` security group, and should be restored with `--manage-master-user-password` so it gets its own RDS managed secret. Then point the app at the new instance by changing both `DB_HOST` and `DB_SECRET_ARN` (not a `DATABASE_URL`; prod does not use one). The app checks the server certificate against the embedded RDS us-east-1 roots, so a restored instance in us-east-1 works without any app change.
- From 015: `final_snapshot_identifier` is fixed (`lifemanager-final`). If that snapshot already exists from an earlier delete, the next delete fails until the old one is removed or renamed. Mention it in the runbook.
- From 016: app and Caddy logs use Docker's default json-file driver with no size limit until the `awslogs` change. The `docker run` lines to change are in `infra/terraform/modules/compute/templates/user_data.sh.tftpl`; the running instance needs the one off script, or a replacement (module README, "Replacing the server"). A replacement wipes `current_tag`, so deploy again right after.
- From 016: `dnf-automatic` installs security updates daily but never reboots, so kernel fixes wait for a reboot. Decide on something simple (a monthly reboot timer, or a runbook step: `sudo dnf needs-restarting -r` and reboot if it says so).
- From 016: restore procedure A also needs IAM. The EC2 role may read only the current RDS secret (`module.database.master_user_secret_arn`), so a restored instance's new secret cannot be read until the Terraform policy changes. Changing the SSM params `db_host` and `db_secret_arn` alone is not enough.
- From 016: Caddy trusts `X-Forwarded-For` from any peer (`trusted_proxies static 0.0.0.0/0 ::/0`). That is safe because `OriginVerify` rejects requests that did not come through CloudFront before any handler reads the IP. Limiting 443 to the CloudFront prefix list (the 014 note above) makes that tighter at the network level; the Caddyfile can stay as is.
- From 016: every `terraform plan` shows an in place change on `module.database.aws_db_parameter_group.main` (`rds.force_ssl` apply method `pending-reboot` to `immediate`). RDS stores `rds.force_ssl = 1` as the engine default (`Source: system`) and reports it as `pending-reboot`, so the diff never settles. Applying it is harmless. Silence it by setting `apply_method = "pending-reboot"` in `modules/database/main.tf` (the value is already 1, so nothing changes on the server) and confirm the plan is clean.
- From 016 review: the EC2 role's `ssm:GetParameter(s)` statement scoped to `parameter/lifemanager/prod/*` limits nothing, because `AmazonSSMManagedInstanceCore` grants both actions on `*`. To really scope it, replace that managed policy with a customer managed copy of it minus `ssm:GetParameter` and `ssm:GetParameters` (keep the `ssmmessages:*`, `ec2messages:*` and `ssm:UpdateInstanceInformation` style actions the agent needs), then check that `start-session`, `send-command` and `deploy.sh` still work. Low risk while this app is alone in the account, so optional.
- From 017: CloudFront access logs are off, and there is no WAF. If logs are wanted, CloudFront standard logging (v2) to CloudWatch Logs or S3 is the cheap option. WAF costs about $5 a month plus $1 per rule; the API's login rate limit covers the main risk for now.
- From 017 (seen live): `app.<domain>` has an AAAA record, so phones and laptops on IPv6 networks log in over IPv6, and the login rate limiter keys on the full address (`ipKey` in `api/internal/core/auth/service.go`). A home or mobile network gets a whole /64, and macOS and iOS rotate temporary addresses inside it, so one device shows up as many IPs over time, and an attacker can spread guesses across their /64 to dodge the per IP limit. The per email limit still caps guesses on each account, so this is defense in depth. Fix: for IPv6, key on the /64 prefix (`netip.ParseAddr`, then `Prefix(64)`); keep IPv4 as the full address. Add a test that two addresses in one /64 share a bucket and that an IPv4 address is unchanged, and update the rate limit line in ARCHITECTURE.md.
- From 019: `deploy.sh` sets `umask 077` for `app.env` and never resets it, so the first deploy on a fresh instance creates `/opt/lifemanager/current_tag` as root only (0600). Every runbook reads it with `sudo cat` for that reason. If this ticket replaces the server anyway (the `awslogs` change), it is a cheap moment to restore the umask after writing `app.env` (or `chmod 644` the tag file) in `templates/deploy.sh`. Optional; the runbooks work either way.
- From the 020 review, query cost: `LastAccountByCategory` and `LastAccount` (`api/db/queries/transactions.sql`, used by quick add's entry hints) look at all of a household's history of one kind, with no date limit. That costs nothing at a few thousand rows. If entry hints ever show up as slow in the logs, bound them to recent history (for example the last year, like the 60 day window `TopCategories` uses) or add an index on `(household_id, category_id, occurred_on DESC, created_at DESC)`. Measure before changing it.
- From 026: the API runs a background job every hour (and once at startup) that adds due recurring occurrences for every household. Failures log at error level as `recurring generation failed` (per household) or `recurring generation: listing households failed`, and the month screen logs `recurring generation before request failed`. A CloudWatch metric filter on those messages, with an alarm, would catch a stuck job, which otherwise only shows up as missing Auto expenses.

## Out of scope

Multi region, Multi AZ, paging/on call tools.

## Acceptance criteria

- [ ] `fmt`, `validate`, `plan` clean; Douglas applied it.
- [ ] App logs visible in CloudWatch Logs.
- [ ] Test alarm: temporarily lower a threshold or use `aws cloudwatch set-alarm-state` to confirm the email arrives.
- [ ] A dump file exists in S3 after manually triggering the timer once.
- [ ] Restore drill B completed and dated in the runbook.
