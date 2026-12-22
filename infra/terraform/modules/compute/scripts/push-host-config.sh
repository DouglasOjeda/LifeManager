#!/bin/bash
# Apply the server scripts to the RUNNING app server, from a laptop:
#
#   infra/terraform/modules/compute/scripts/push-host-config.sh
#
# Terraform ignores user data changes on an existing instance (they would
# replace the server), so edits to templates/deploy.sh, templates/backup.sh
# or templates/host-config.sh reach the server this way. It copies the three
# files to /opt/lifemanager over SSM (no SSH) and runs host-config.sh, which
# rewrites the systemd units and restarts Caddy and the app (a few seconds
# of downtime). Run it after `terraform apply`, since the new units expect
# what Terraform creates (log groups, IAM, the backup bucket).
#
# Needs: the AWS CLI logged in (aws sso login --profile lifemanager),
# terraform init done in envs/prod, jq, gzip, base64.
set -euo pipefail

PROFILE=${AWS_PROFILE:-lifemanager}
REGION=us-east-1

here=$(cd "$(dirname "$0")" && pwd)
templates="$here/../templates"
prod="$here/../../../envs/prod"

out() { terraform -chdir="$prod" output -raw "$1"; }
instance=$(out instance_id)
api_domain=$(out api_domain)
image_repo=$(out ecr_repository_url)

# gzip + base64 keeps each file on one line with no quoting problems.
b64() { gzip -9 -c "$templates/$1" | base64 | tr -d '\n'; }

script=$(
  cat <<SCRIPT
set -euo pipefail
cd /opt/lifemanager
echo '$(b64 deploy.sh)' | base64 -d | gunzip > deploy.sh.new
echo '$(b64 backup.sh)' | base64 -d | gunzip > backup.sh.new
echo '$(b64 host-config.sh)' | base64 -d | gunzip > host-config.sh.new
for f in deploy.sh backup.sh host-config.sh; do
  chmod 750 \$f.new
  mv \$f.new \$f
done
./host-config.sh '$api_domain' '$image_repo'
SCRIPT
)
params=$(jq -n --arg s "$script" '{commands: [$s]}')

echo "Applying host config to $instance ($api_domain)"
command_id=$(aws ssm send-command --profile "$PROFILE" --region "$REGION" \
  --document-name AWS-RunShellScript \
  --instance-ids "$instance" \
  --comment "push-host-config" \
  --parameters "$params" \
  --query Command.CommandId --output text)

# Poll until it finishes (up to 5 minutes). Right after send-command the
# invocation may not exist yet, so an error counts as "not done yet".
status=Pending
for _ in $(seq 60); do
  sleep 5
  status=$(aws ssm get-command-invocation --profile "$PROFILE" --region "$REGION" \
    --command-id "$command_id" --instance-id "$instance" \
    --query Status --output text 2>/dev/null || echo Pending)
  case $status in
    Pending | InProgress | Delayed) ;;
    *) break ;;
  esac
done

aws ssm get-command-invocation --profile "$PROFILE" --region "$REGION" \
  --command-id "$command_id" --instance-id "$instance" \
  --query '[StandardOutputContent, StandardErrorContent]' --output text

if [ "$status" != Success ]; then
  echo "push-host-config: finished with status $status" >&2
  exit 1
fi
echo "push-host-config: done"
