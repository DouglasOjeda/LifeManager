#!/bin/bash
# Logical backup of the prod database: pg_dump to S3.
#
# Run by lifemanager-backup.timer every Sunday at 3:00 am Central. By hand:
#   sudo systemctl start lifemanager-backup      # waits until it finishes
#   sudo journalctl -u lifemanager-backup -n 50  # what it printed
#
# Steps: read config from SSM, read the DB password from Secrets Manager,
# pg_dump --format=custom with the postgres:17 image, check the file with
# pg_restore --list, upload it to s3://<backup bucket>/pg_dump/YYYY-MM-DD.dump
# (date in Central time), remove dangling Docker images. Each docker step is
# limited to 20 minutes. Exits non zero on any failure.
#
# It also writes one JSON line to the app's CloudWatch log group (stream
# "backup"), in the app's own log shape: "backup finished" at INFO, or
# "backup failed" at ERROR, which the job failure alarm watches.
#
# Installed in /opt/lifemanager by user data or push-host-config.sh from
# infra/terraform/modules/compute/templates/backup.sh in the repo.
set -euo pipefail

REGION=us-east-1
PARAMS=/lifemanager/prod
LOG_GROUP=/lifemanager/prod/app
LOG_STREAM=backup
WORK=/var/tmp/lifemanager-backup
PG_IMAGE=postgres:17
# The pg_dump and pg_restore containers run under this name, so a hung one
# can be removed on the way out.
CONTAINER=lifemanager-backup-pg
# Longest any one docker step may take. A hung step would otherwise never
# finish, so the failure alarm would never fire. timeout exits 124, which
# counts as a failure like any other. The dump takes seconds today.
STEP_TIMEOUT=20m
# RDS's CA certificates for us-east-1, so pg_dump can check the server's
# certificate (sslmode=verify-full), like the app does.
RDS_CA_URL=https://truststore.pki.rds.amazonaws.com/us-east-1/us-east-1-bundle.pem

step=starting
log() { echo "backup: $*"; }

# One JSON log line to CloudWatch. Best effort: a CloudWatch problem is
# printed but never changes the result of the backup.
cloudwatch() {
  local events
  events=$(python3 -c '
import json, sys, time, datetime
line = {
    "time": datetime.datetime.now(datetime.timezone.utc).isoformat(),
    "level": sys.argv[1],
    "msg": sys.argv[2],
    "detail": sys.argv[3],
}
print(json.dumps([{"timestamp": int(time.time() * 1000), "message": json.dumps(line)}]))
' "$1" "$2" "$3") || return 0
  aws logs create-log-stream --region "$REGION" --log-group-name "$LOG_GROUP" \
    --log-stream-name "$LOG_STREAM" 2>/dev/null || true
  aws logs put-log-events --region "$REGION" --log-group-name "$LOG_GROUP" \
    --log-stream-name "$LOG_STREAM" --log-events "$events" >/dev/null ||
    log "could not write to CloudWatch Logs"
}

on_error() {
  local status=$?
  trap - ERR
  log "FAILED while $step (exit $status)" >&2
  cloudwatch ERROR "backup failed" "failed while $step (exit $status)"
  exit "$status"
}
trap on_error ERR
# On the way out, also remove the container if a timeout left it behind.
# (timeout stops the docker client, which passes the signal on to the
# container; this is the backstop.)
trap 'docker rm -f "$CONTAINER" >/dev/null 2>&1; rm -rf "$WORK"' EXIT

param() {
  aws ssm get-parameter --region "$REGION" --name "$PARAMS/$1" \
    --query Parameter.Value --output text
}

# Reads one field of the secret's JSON from stdin.
json_field() {
  python3 -c 'import json, sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"
}

step="reading config from SSM"
db_host=$(param db_host)
db_secret_arn=$(param db_secret_arn)
bucket=$(param backup_bucket)

step="reading the database password"
secret=$(aws secretsmanager get-secret-value --region "$REGION" \
  --secret-id "$db_secret_arn" --query SecretString --output text)
db_user=$(json_field username <<<"$secret")
PGPASSWORD=$(json_field password <<<"$secret")
export PGPASSWORD
unset secret

file="$(TZ=America/Chicago date +%F).dump"
key="pg_dump/$file"

step="preparing $WORK"
rm -rf "$WORK"
mkdir -m 700 "$WORK"
curl -fsS --max-time 30 -o "$WORK/rds-ca.pem" "$RDS_CA_URL"

step="pulling $PG_IMAGE"
timeout "$STEP_TIMEOUT" docker pull --quiet "$PG_IMAGE" >/dev/null

# The password goes in by name only (-e PGPASSWORD), so it never shows up
# in the process list.
step="running pg_dump"
log "dumping lifemanager from $db_host"
timeout "$STEP_TIMEOUT" docker run --rm --name "$CONTAINER" \
  -e PGPASSWORD -v "$WORK:/backup" "$PG_IMAGE" \
  pg_dump --format=custom --file="/backup/$file" \
  "host=$db_host port=5432 dbname=lifemanager user=$db_user sslmode=verify-full sslrootcert=/backup/rds-ca.pem"

step="checking the dump"
timeout "$STEP_TIMEOUT" docker run --rm --name "$CONTAINER" \
  -v "$WORK:/backup:ro" "$PG_IMAGE" pg_restore --list "/backup/$file" >/dev/null
size=$(stat -c %s "$WORK/$file")

step="uploading to s3://$bucket/$key"
aws s3 cp --region "$REGION" --only-show-errors "$WORK/$file" "s3://$bucket/$key"

log "uploaded s3://$bucket/$key ($size bytes)"
cloudwatch INFO "backup finished" "s3://$bucket/$key, $size bytes"

# Each weekly pull of postgres:17 can leave the previous one behind as an
# untagged (dangling) image, and nothing else would ever delete it. Remove
# dangling images so they never fill the disk. Best effort: the backup
# already succeeded.
docker image prune -f || true
