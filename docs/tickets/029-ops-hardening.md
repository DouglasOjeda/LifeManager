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

## Out of scope

Multi region, Multi AZ, paging/on call tools.

## Acceptance criteria

- [ ] `fmt`, `validate`, `plan` clean; Douglas applied it.
- [ ] App logs visible in CloudWatch Logs.
- [ ] Test alarm: temporarily lower a threshold or use `aws cloudwatch set-alarm-state` to confirm the email arrives.
- [ ] A dump file exists in S3 after manually triggering the timer once.
- [ ] Restore drill B completed and dated in the runbook.
