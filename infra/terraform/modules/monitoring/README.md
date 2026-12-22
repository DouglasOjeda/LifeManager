# Monitoring module

Tells Douglas by email when something breaks, and keeps the logs that explain why. Added in ticket 029.

## What it builds

```
SNS topic "lifemanager-alerts" ──► email subscription (var alert_email, confirm the link once)
    ▲
    │ every alarm, on ALARM and again on OK
    │
CloudWatch alarms
├── lifemanager-ec2-system-check-failed    StatusCheckFailed_System ≥ 1 for 2 min   + EC2 recover action
├── lifemanager-ec2-instance-check-failed  StatusCheckFailed_Instance ≥ 1 for 5 min
├── lifemanager-ec2-cpu-high               CPU > 80% for 15 min
├── lifemanager-rds-free-storage-low       FreeStorageSpace < 2 GB
├── lifemanager-rds-cpu-high               CPU > 80% for 15 min
├── lifemanager-app-errors                 > 5 app lines at level ERROR in 5 min
├── lifemanager-job-failed                 ≥ 1 "backup failed" or recurring generation failure
└── lifemanager-app-down                   Route 53 health check failing for 3 min (optional)

CloudWatch Logs, 30 days
├── /lifemanager/prod/app     streams: app (the API container), backup (backup.sh's result line)
│     metric filters: AppErrors, JobFailures (namespace LifeManager)
└── /lifemanager/prod/caddy   stream: caddy

IAM: the instance role may CreateLogStream and PutLogEvents on those two groups only.
Route 53 health check: HTTPS app.<domain>/api/v1/health, every 30 s from 3 regions.
```

## Concepts

**CloudWatch Logs.** A central place for logs. Docker on the server sends each container's output to a log group with its `awslogs` log driver (set in `compute/templates/host-config.sh`). In the console (**CloudWatch → Log groups**) you can read a stream live, or search across days with **Logs Insights**. Logs survive the server being replaced, unlike `journalctl`. Retention is 30 days, so the groups never grow forever. Ingestion costs $0.50 per GB; this app writes a few MB a month.

**Metric filters.** A filter watches a log group and turns matching lines into a number (a custom metric) that an alarm can watch. The app logs JSON in prod, so the patterns match fields exactly: `{ $.level = "ERROR" }` counts errors, and the job filter matches the exact `msg` of the backup and recurring job failure lines.

**CloudWatch alarms and SNS.** An alarm watches one metric and changes state (OK, ALARM, INSUFFICIENT_DATA) when it crosses a threshold for a number of periods. On a state change it runs its actions; here that is publishing to the SNS topic, and SNS emails every confirmed subscriber. Alarms also email when they go back to OK, so you know it recovered. Standard alarms cost $0.10 each a month; the first 10 are free.

**EC2 auto recovery.** `StatusCheckFailed_System` means AWS's side failed: the physical host, its power or its network. The alarm's `arn:aws:automate:us-east-1:ec2:recover` action moves the instance to healthy hardware and keeps the same instance id, private IP, Elastic IP and disk. It is the same as a reboot from the app's point of view: Caddy and the app start again on boot. `StatusCheckFailed_Instance` is the other kind: the OS itself is stuck (out of memory, a full disk, a bad kernel). AWS cannot fix that one, so it only emails; a reboot usually does (runbook).

**Missing data.** When the instance is stopped, EC2 sends no data points and the EC2 alarms go to INSUFFICIENT_DATA, which emails nobody. The log alarms treat missing data as fine (no error lines is the normal case). The health check alarm treats missing data as down.

**Route 53 health check (optional).** The only alarm that checks the app the way a user reaches it. Health checkers in 3 regions request `https://app.<domain>/api/v1/health` every 30 seconds. The request goes through CloudFront like any viewer's, so CloudFront adds the `X-Origin-Verify` header (calling `api.<domain>` directly would be refused, and since ticket 029 port 443 only accepts CloudFront anyway). It catches the app container down, Caddy or its certificate broken, the database unreachable (health answers 503), and the instance stopped. Cost: about $1.50 to $1.75 a month ($0.50 or $0.75 for the check, depending on whether AWS counts CloudFront as an AWS endpoint, plus $1 for HTTPS). That is more than the ticket's first guess, but it is the alarm most likely to matter. Turn it off with `enable_health_check = false` in `envs/prod/terraform.tfvars`. Each check is also a `request` line in the app log, a few hundred thousand small lines a month (cents).

## Settings

| Alarm | Metric | Threshold | Why |
| --- | --- | --- | --- |
| ec2-system-check-failed | `StatusCheckFailed_System`, max, 1 min | ≥ 1 for 2 min | Short, so recovery starts quickly; 2 minutes skips a single blip |
| ec2-instance-check-failed | `StatusCheckFailed_Instance`, max, 1 min | ≥ 1 for 5 min | Long enough to skip a reboot |
| ec2-cpu-high | `CPUUtilization`, avg, 5 min | > 80% for 15 min | Normal use is a few percent |
| rds-free-storage-low | `FreeStorageSpace`, min, 5 min | < 2 GB | Storage autoscaling also starts near 2 GB (10% of 20 GB), so this usually means "growing", not "full" |
| rds-cpu-high | `CPUUtilization`, avg, 5 min | > 80% for 15 min | |
| app-errors | `LifeManager/AppErrors`, sum, 5 min | > 5 | One error is often a single bad request; several in a row is a problem |
| job-failed | `LifeManager/JobFailures`, sum, 5 min | ≥ 1 | The weekly backup fails once a week at most, and the recurring job once an hour, so one is enough |
| app-down | `AWS/Route53 HealthCheckStatus`, min, 1 min | < 1 for 3 min | A deploy restart takes seconds, so it never fires on a normal deploy |

## Apply checklist

1. Add `alert_email` to `envs/prod/terraform.tfvars`.
2. `terraform plan`, read it, `terraform apply`.
3. Click the link in the "AWS Notification - Subscription Confirmation" email. Until then nothing is delivered.
4. Point the containers at the log groups: `modules/compute/scripts/push-host-config.sh` (compute README).
5. Send a test alarm (`docs/runbooks/operations.md`, "Alarms").

## Cost

| Item | Monthly |
| --- | --- |
| 8 alarms (first 10 standard alarms free) | $0 |
| Logs ingestion and storage, a few MB | pennies |
| SNS email | free (first 1,000 emails) |
| Route 53 HTTPS health check (optional) | ~$1.50 to $1.75 |
