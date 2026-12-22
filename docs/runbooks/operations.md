# Runbook: operations

Short recipes for running the app in prod. Deploys and rollback are in `docs/runbooks/deploy.md`; more detail on each piece is in the module READMEs under `infra/terraform/modules/`.

All commands assume the AWS CLI profile `lifemanager` (`aws sso login --profile lifemanager` when the session expires) and are run from `infra/terraform/envs/prod` when they use `terraform output`.

## Concepts

**CloudWatch Logs.** The central place for logs. Docker on the server sends the app's and Caddy's output to two log groups, `/lifemanager/prod/app` and `/lifemanager/prod/caddy`. You can read and search them from the console or the CLI without opening a shell, and they survive the server being replaced. Each group keeps 30 days, so it never grows forever.

**CloudWatch alarms and SNS.** An alarm watches one metric (CPU, a status check, a count of error log lines) and changes to ALARM when it crosses a threshold for long enough. Its action publishes to the SNS topic `lifemanager-alerts`, and SNS emails you. You get a second email when it goes back to OK.

**EC2 auto recovery.** If the hardware under the instance fails its system status check, an alarm tells AWS to move the instance to healthy hardware. It keeps the same instance id, IP addresses and disk, so it looks like a reboot: Caddy and the app start again by themselves.

**RDS backups vs a separate dump.** RDS takes a daily snapshot and keeps 7 days of point in time restore. Those backups live in the same account and are deleted with the instance after the retention window (only the final snapshot stays). So once a week the server also runs `pg_dump` and uploads the file to S3. That is a second, independent copy you can restore anywhere, even into the local docker Postgres.

Details for each piece: `infra/terraform/modules/monitoring/README.md` and `infra/terraform/modules/backups/README.md`.

## Open a shell on the server

```
aws ssm start-session --profile lifemanager --target $(terraform output -raw instance_id)
```

You land in `sh` as `ssm-user`, which can `sudo`. There is no SSH. If it says the target is not connected, the instance is stopped or just booted; wait a minute. `exit` leaves.

## App logs

From the laptop, no shell needed (CloudWatch Logs, kept 30 days):

```
aws logs tail /lifemanager/prod/app --profile lifemanager --follow             # follow
aws logs tail /lifemanager/prod/app --profile lifemanager --since 1h           # recent
aws logs tail /lifemanager/prod/app --profile lifemanager --since 1d \
  --filter-pattern '{ $.level = "ERROR" }'                                     # errors only
aws logs tail /lifemanager/prod/app --profile lifemanager --since 8d --log-stream-names backup   # backup results
aws logs tail /lifemanager/prod/caddy --profile lifemanager --since 1h        # Caddy
```

In the console: **CloudWatch → Logs Insights**, pick `/lifemanager/prod/app`, and for example:

```
fields @timestamp, level, msg, err
| filter level = "ERROR"
| sort @timestamp desc
```

```
fields @timestamp, method, path, status, duration_ms
| filter msg = "request" and duration_ms > 500
| sort duration_ms desc
```

On the server the same lines are still in the journal:

```
sudo journalctl -u lifemanager -f                       # follow (JSON lines)
sudo journalctl -u caddy -f                             # Caddy: HTTPS certificates, proxy errors
sudo docker ps                                          # caddy and app should both be up
cat /opt/lifemanager/current_tag                        # deployed git sha (sudo if an old deploy made it root only)
sudo systemctl restart lifemanager                      # restart the app on the same image
systemctl list-timers 'lifemanager-*'                   # next backup and reboot check
```

`curl https://api.rouglifemanager.com` from a laptop times out since ticket 029: port 443 on the server only accepts CloudFront. Use `https://app.rouglifemanager.com/api/...`.

## Alarms

Emails come from AWS Notifications to the `alert_email` in `terraform.tfvars`. Each alarm emails once when it goes to ALARM and once when it is OK again. The console shows them all under **CloudWatch → Alarms**.

| Alarm | Means | What to do |
| --- | --- | --- |
| `lifemanager-app-down` | `https://app.<domain>/api/v1/health` failed for 3 minutes, seen through CloudFront | `curl -i https://app.rouglifemanager.com/api/v1/health`. 503 `db_unavailable`: the database (is it stopped? RDS console). 502/504: the server or the app; open a shell, `sudo docker ps`, `sudo journalctl -u lifemanager -n 100`. Expected while things are stopped on purpose |
| `lifemanager-app-errors` | More than 5 error lines in 5 minutes | Read them: `aws logs tail ... --filter-pattern '{ $.level = "ERROR" }'` (above). If a deploy just went out, consider rolling back |
| `lifemanager-job-failed` | The backup failed, or recurring generation failed | `aws logs tail /lifemanager/prod/app --profile lifemanager --since 1d --filter-pattern '{ $.msg = "*failed*" }'`. Backup: on the server `sudo journalctl -u lifemanager-backup -n 50`, fix, then `sudo systemctl start lifemanager-backup`. Recurring: the job retries every hour; missing Auto expenses appear once it succeeds |
| `lifemanager-ec2-system-check-failed` | AWS hardware trouble; AWS is moving the instance | Nothing, usually. Wait for the OK email, then check the health URL |
| `lifemanager-ec2-instance-check-failed` | The OS is stuck (memory, disk, kernel) | Reboot: `aws ec2 reboot-instances --profile lifemanager --instance-ids $(terraform output -raw instance_id)`. If it keeps happening, open a shell and look at `df -h`, `free -m` |
| `lifemanager-ec2-cpu-high`, `lifemanager-rds-cpu-high` | CPU over 80% for 15 minutes | Something is looping or there is unusual traffic. Logs Insights on `request` lines, by path |
| `lifemanager-rds-free-storage-low` | Under 2 GB free | Storage autoscaling grows the disk up to 50 GB on its own. If it keeps firing, look at what grew |

**Confirm the subscription once.** After the first apply AWS emails "AWS Notification - Subscription Confirmation". Click the link, or nothing is delivered. Check with:

```
aws sns list-subscriptions-by-topic --profile lifemanager --topic-arn $(terraform output -raw alerts_topic_arn)
# SubscriptionArn is "PendingConfirmation" until the link is clicked
```

**Test an alarm.** Force one into ALARM; the email should arrive within a minute. It goes back to OK by itself at its next evaluation (and emails again).

```
aws cloudwatch set-alarm-state --profile lifemanager --alarm-name lifemanager-app-errors \
  --state-value ALARM --state-reason "Testing the alert email"
```

Do not test with `lifemanager-ec2-system-check-failed`: its ALARM action also asks AWS to recover the instance.

## Run lmctl in prod

On the server, set the image once per session:

```
REPO=$(aws ssm get-parameter --region us-east-1 \
  --name /lifemanager/prod/ecr_repo_url \
  --query Parameter.Value --output text)
TAG=$(sudo cat /opt/lifemanager/current_tag)
IMAGE="$REPO:$TAG"
lmctl() {
  sudo docker run --rm -it --network lm --env-file /opt/lifemanager/app.env \
    --entrypoint /app/lmctl "$IMAGE" "$@"
}
```

Then:

```
lmctl list-users
lmctl reset-password --email <email>          # asks for the new one twice; logs out all their sessions
lmctl create-user --email <email> --name <name> --household-id <id from list-users> --role viewer
lmctl set-role --email <email> --household-id <id> --role editor
lmctl disable-user --email <email>
lmctl help
```

Locked yourself out? Open a shell from the laptop (above) and run `reset-password`. Only AWS access is needed, not the app.

## Connect to the prod database

The database only accepts connections from the app server, so tunnel through it. Full explanation in `infra/terraform/modules/database/README.md`.

Terminal 1, leave it running:

```
aws ssm start-session --profile lifemanager --target $(terraform output -raw instance_id) \
  --document-name AWS-StartPortForwardingSessionToRemoteHost \
  --parameters host=$(terraform output -raw db_address),portNumber=5432,localPortNumber=15432
```

Terminal 2:

```
export PGPASSWORD=$(aws secretsmanager get-secret-value --profile lifemanager \
  --secret-id "$(terraform output -raw db_secret_arn)" \
  --query SecretString --output text | jq -r .password)
psql "host=localhost port=15432 dbname=lifemanager user=lifemanager_admin sslmode=require"
```

The password rotates every 7 days; read it fresh each time. This is the master user and can change anything: prefer reads, and put schema changes in migrations.

## Roll back

See "Rollback" in `docs/runbooks/deploy.md`.

## Backups

Two copies of the data:

| | RDS automated backups | Weekly dump |
| --- | --- | --- |
| What | Daily snapshot plus transaction logs | `pg_dump --format=custom` file |
| Where | RDS, same account, tied to the instance | `s3://lifemanager-backups-<account id>/pg_dump/YYYY-MM-DD.dump` |
| Kept | 7 days, restore to any second in them | 1 year (Glacier Instant Retrieval after 30 days) |
| Restore | Procedure A below: a new RDS instance | Procedure B below: anywhere, even locally |

The dump runs every Sunday at 3:00 am Central (`lifemanager-backup.timer` on the server). If it fails, `lifemanager-job-failed` emails. Run one now, on the server:

```
sudo systemctl start lifemanager-backup        # waits until it finishes
sudo journalctl -u lifemanager-backup -n 20    # ends with "backup: uploaded s3://..."
```

List the dumps from the laptop:

```
aws s3 ls --profile lifemanager "s3://$(terraform output -raw backup_bucket)/pg_dump/"
```

## Restore from backup

### A: RDS point in time restore to a new instance

For "the database is broken or something deleted data in the last 7 days". RDS never restores over the existing instance; it makes a new one, and you point the app at it.

1. Pick the time just before the problem, in UTC.
2. Restore. Console: **RDS → Databases → lifemanager → Actions → Restore to point in time**. Use the same settings as the original: DB instance identifier `lifemanager-restored`, `db.t4g.micro`, Single AZ, DB subnet group `lifemanager`, not publicly accessible, VPC security group `lifemanager-db` only (remove `default`), DB parameter group `lifemanager-postgres17`, certificate authority `rds-ca-rsa2048-g1`, and credentials **Managed in AWS Secrets Manager**, so it gets its own secret. Or from the CLI:

   ```
   aws rds restore-db-instance-to-point-in-time --profile lifemanager \
     --source-db-instance-identifier lifemanager \
     --target-db-instance-identifier lifemanager-restored \
     --restore-time 2026-12-20T15:00:00Z \
     --db-instance-class db.t4g.micro \
     --db-subnet-group-name lifemanager \
     --vpc-security-group-ids $(terraform output -raw db_security_group_id) \
     --db-parameter-group-name lifemanager-postgres17 \
     --ca-certificate-identifier rds-ca-rsa2048-g1 \
     --no-publicly-accessible --no-multi-az \
     --manage-master-user-password
   aws rds wait db-instance-available --profile lifemanager --db-instance-identifier lifemanager-restored
   ```

   (`--use-latest-restorable-time` in place of `--restore-time` takes the newest point.) It takes 10 to 20 minutes.
3. Read its host name and its new secret:

   ```
   aws rds describe-db-instances --profile lifemanager --db-instance-identifier lifemanager-restored \
     --query 'DBInstances[0].[Endpoint.Address, MasterUserSecret.SecretArn]' --output text
   ```

4. Point the app at it through Terraform, not by editing SSM by hand. The instance role may read only the one DB secret Terraform gave it, so the IAM policy has to change along with the `db_host` and `db_secret_arn` parameters. In `infra/terraform/envs/prod/main.tf`, in `module "compute"`, temporarily replace the two database inputs:

   ```hcl
   db_address    = "<address from step 3>"   # was module.database.address
   db_secret_arn = "<secret ARN from step 3>" # was module.database.master_user_secret_arn
   ```

   `terraform plan` should show only the two SSM parameters and the `app` IAM policy changing. Apply.
5. Redeploy so `deploy.sh` writes the new values into `app.env`: `gh workflow run deploy.yml --ref main`. The app checks the server certificate against the RDS us-east-1 roots it embeds, which covers any instance in us-east-1, so no app change is needed. The weekly backup reads the same parameters, so it follows too.
6. Check: `curl -s https://app.rouglifemanager.com/api/v1/health`, log in, look at the data.

Leave the old instance alone until you are sure (it has deletion protection; stopping it saves money). The RDS alarms still watch the old instance until the restored one is brought under Terraform. Doing that properly is a separate, careful change (rename the instances so the restored one becomes `lifemanager`, then `terraform state rm` and `terraform import` it, and revert step 4); plan it when needed rather than in the middle of an incident.

The final snapshot name is fixed (`lifemanager-final`). If one with that name is left from an earlier delete, the next delete of an instance fails until the old snapshot is deleted or renamed.

### B: latest dump into the local docker Postgres

For "I want the data somewhere else", and the drill that proves the dumps work. Needs Docker and the repo. The dump has real data in it: keep it out of the repo and delete it when done.

```
# 1. Download the newest dump (from infra/terraform/envs/prod)
BUCKET=$(terraform output -raw backup_bucket)
LATEST=$(aws s3 ls --profile lifemanager "s3://$BUCKET/pg_dump/" | sort | tail -n 1 | awk '{print $4}')
mkdir -p ~/lifemanager-restore
aws s3 cp --profile lifemanager "s3://$BUCKET/pg_dump/$LATEST" ~/lifemanager-restore/latest.dump

# 2. Restore into an empty local database (from the repo root). This wipes local dev data.
cd "$(git rev-parse --show-toplevel)"
make db-up
docker compose exec -T db dropdb -U lifemanager --force lifemanager
docker compose exec -T db createdb -U lifemanager lifemanager
docker compose exec -T db pg_restore --no-owner --no-acl -U lifemanager -d lifemanager \
  < ~/lifemanager-restore/latest.dump

# 3. Run the app against it and log in with your prod email and password
make migrate     # should apply nothing: the dump has the schema and goose's version table
make dev         # http://localhost:5173
```

`--no-owner` and `--no-acl` skip prod's owner (`lifemanager_admin`) and grants, which do not exist locally. Afterwards: `make db-reset` to get clean dev data back, and `rm -r ~/lifemanager-restore`.

**Drill B last done:** 2026-12-21, by Douglas, with the first dump (`pg_dump/2026-12-21.dump`, 41,860 bytes). Do it again after big schema changes, or once a year.

## Updates and reboots

`dnf-automatic` installs security updates every day. Every Sunday at 4:30 am Central, `lifemanager-reboot-if-needed.timer` reboots the server only if `dnf needs-restarting -r` says an update (a kernel, for example) needs it. The API is down for a minute or two; the health check alarm needs 3 minutes, so it normally does not email. To check by hand on the server: `sudo dnf needs-restarting -r`, and `sudo journalctl -u lifemanager-reboot-if-needed` for what the timer decided.

## Stop everything to save money

Stopping the server and the database saves about $24 a month (the instance hours). What keeps costing while stopped: the Elastic IP (~$3.60, charged even when not attached to a running instance), the server's disk (~$1.60), the database storage and backups (~$2.30), the secret ($0.40), the hosted zone ($0.50) and the health check (~$1.75, unless turned off). So about $10 a month instead of about $35.

Stop:

```
aws ec2 stop-instances --profile lifemanager --instance-ids $(terraform output -raw instance_id)
aws rds stop-db-instance --profile lifemanager --db-instance-identifier lifemanager
```

Start, database first (it takes about 5 minutes):

```
aws rds start-db-instance --profile lifemanager --db-instance-identifier lifemanager
aws rds wait db-instance-available --profile lifemanager --db-instance-identifier lifemanager
aws ec2 start-instances --profile lifemanager --instance-ids $(terraform output -raw instance_id)
```

Caddy and the app start by themselves on boot, with the same tag, certificate and IP. Check with `curl -s https://app.rouglifemanager.com/api/v1/health`.

What it breaks while stopped:

- **The app.** The web app still loads (from CloudFront, or the phone's cache), but every API call fails, so you cannot log in or see anything. CloudFront answers `/api` with a 502 or 504.
- **Alarms.** `lifemanager-app-down` emails after 3 minutes, as it should. The EC2 alarms go quiet (no data). The health check keeps costing its ~$1.75 a month; to silence it for a long stop, set `enable_health_check = false` and apply.
- **Backups.** The Sunday dump does not run while the server is off; it runs at the next boot (`Persistent=true`).
- **Deploys.** The `deploy-api` job fails at the SSM step (the instance is not connected). Start things first, then use Run workflow.
- **RDS starts itself again after 7 days.** AWS does not let a database stay stopped longer, and it does not tell you. If you want it stopped for longer, stop it again each week (or delete the stack, which is a bigger decision: deletion protection, final snapshot, see the database README).
- If only the database is stopped, the app keeps running and fails every request that needs data; it recovers by itself once the database is back.

## What it costs

Roughly $35 a month running:

| Item | Monthly |
| --- | --- |
| EC2 `t4g.small` | ~$12 |
| RDS `db.t4g.micro` + 20 GB | ~$14 |
| Elastic IP (public IPv4) | ~$3.60 |
| EC2 disk 20 GB gp3 | ~$1.60 |
| Route 53 hosted zone | $0.50 |
| Secrets Manager secret | ~$0.40 |
| Route 53 health check (HTTPS) | ~$1.50 to $1.75 |
| CloudFront, S3, ECR, Parameter Store, IAM | free or pennies at this size |
| CloudWatch Logs, alarms, SNS, backups bucket | pennies (8 alarms are inside the 10 free) |

Details and the reasons behind each choice are in the Cost section of each module README. The budget `lifemanager-monthly` emails at 50% and 100% of $40, and when the forecast passes $40.

Where to see real spend: AWS console → **Billing and Cost Management → Cost Explorer**, group by **Service**, last 3 months. Data lags about a day. **Bills** shows the current month's charges line by line. The domain is billed by Porkbun, not AWS.
