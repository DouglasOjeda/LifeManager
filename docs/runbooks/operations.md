# Runbook: operations

Short recipes for running the app in prod. Deploys and rollback are in `docs/runbooks/deploy.md`; more detail on each piece is in the module READMEs under `infra/terraform/modules/`.

All commands assume the AWS CLI profile `lifemanager` (`aws sso login --profile lifemanager` when the session expires) and are run from `infra/terraform/envs/prod` when they use `terraform output`.

## Open a shell on the server

```
aws ssm start-session --profile lifemanager --target $(terraform output -raw instance_id)
```

You land in `sh` as `ssm-user`, which can `sudo`. There is no SSH. If it says the target is not connected, the instance is stopped or just booted; wait a minute. `exit` leaves.

## App logs

On the server:

```
sudo journalctl -u lifemanager -f                       # follow (JSON lines)
sudo journalctl -u lifemanager --since "1 hour ago"     # recent
sudo journalctl -u lifemanager | grep '"level":"ERROR"' # errors only
sudo journalctl -u caddy -f                             # Caddy: HTTPS certificates, proxy errors
sudo docker ps                                          # caddy and app should both be up
sudo cat /opt/lifemanager/current_tag                   # deployed git sha (root only, so sudo)
sudo systemctl restart lifemanager                      # restart the app on the same image
```

Logs stay on the instance until ticket 029 ships them to CloudWatch, and are lost if the server is replaced.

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

## Stop everything to save money

Stopping the server and the database saves about $24 a month (the instance hours). What keeps costing while stopped: the Elastic IP (~$3.60, charged even when not attached to a running instance), the server's disk (~$1.60), the database storage and backups (~$2.30), the secret ($0.40) and the hosted zone ($0.50). So about $8.50 a month instead of about $33.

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
- **Deploys.** The `deploy-api` job fails at the SSM step (the instance is not connected). Start things first, then use Run workflow.
- **RDS starts itself again after 7 days.** AWS does not let a database stay stopped longer, and it does not tell you. If you want it stopped for longer, stop it again each week (or delete the stack, which is a bigger decision: deletion protection, final snapshot, see the database README).
- If only the database is stopped, the app keeps running and fails every request that needs data; it recovers by itself once the database is back.

## What it costs

Roughly $33 a month running:

| Item | Monthly |
| --- | --- |
| EC2 `t4g.small` | ~$12 |
| RDS `db.t4g.micro` + 20 GB | ~$14 |
| Elastic IP (public IPv4) | ~$3.60 |
| EC2 disk 20 GB gp3 | ~$1.60 |
| Route 53 hosted zone | $0.50 |
| Secrets Manager secret | ~$0.40 |
| CloudFront, S3, ECR, Parameter Store, IAM | free or pennies at this size |

Details and the reasons behind each choice are in the Cost section of each module README. The budget `lifemanager-monthly` emails at 50% and 100% of $40, and when the forecast passes $40.

Where to see real spend: AWS console → **Billing and Cost Management → Cost Explorer**, group by **Service**, last 3 months. Data lags about a day. **Bills** shows the current month's charges line by line. The domain is billed by Porkbun, not AWS.
