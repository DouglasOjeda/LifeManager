#!/bin/bash
# Deploy one API image to this server: sudo /opt/lifemanager/deploy.sh <tag>
#
# <tag> is an image tag in the ECR repo (CI uses the git sha). Steps:
#   1. write the app's env file from SSM Parameter Store
#   2. log Docker in to ECR and pull the image
#   3. run migrations with the new image (stop here if they fail; the old
#      app keeps running)
#   4. point the lifemanager service at the new tag and restart it
#   5. wait up to 30 seconds for /api/v1/health to answer 200
# Exits non zero if any step fails. Rollback: run it again with the
# previous tag (it prints it).
#
# Installed in /opt/lifemanager by user data or push-host-config.sh from
# infra/terraform/modules/compute/templates/deploy.sh in the repo.
set -euo pipefail

REGION=us-east-1
PARAMS=/lifemanager/prod
DIR=/opt/lifemanager
HEALTH_TIMEOUT=30

tag=${1:-}
if [[ ! $tag =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]; then
  echo "usage: $0 <image tag>   (letters, digits, _ . - only)" >&2
  exit 2
fi

log() { echo "deploy: $*"; }

param() {
  aws ssm get-parameter --region "$REGION" --name "$PARAMS/$1" \
    --with-decryption --query Parameter.Value --output text
}

# --- 1. Env file --------------------------------------------------------------
# The DB password is NOT written here. The app reads it from Secrets Manager
# itself at connect time, because RDS rotates it every 7 days.
log "reading config from SSM $PARAMS"
app_origin=$(param app_origin)
origin_verify_secret=$(param origin_verify_secret)
db_secret_arn=$(param db_secret_arn)
db_host=$(param db_host)
repo=$(param ecr_repo_url)
image="$repo:$tag"

# umask 077 only inside the ( ) subshell: the env file is created root
# only, and later files (current_tag) get the normal mode.
(
  umask 077
  cat > "$DIR/app.env.new" <<EOF
APP_ENV=prod
HTTP_ADDR=:8080
APP_ORIGIN=$app_origin
ORIGIN_VERIFY_SECRET=$origin_verify_secret
DB_SECRET_ARN=$db_secret_arn
DB_HOST=$db_host
DB_NAME=lifemanager
AWS_REGION=$REGION
EOF
)
mv "$DIR/app.env.new" "$DIR/app.env"
chmod 600 "$DIR/app.env"

# --- 2. Pull --------------------------------------------------------------------
log "pulling $image"
aws ecr get-login-password --region "$REGION" |
  docker login --username AWS --password-stdin "${repo%%/*}" >/dev/null
docker pull --quiet "$image"

# --- 3. Migrate -----------------------------------------------------------------
log "running migrations"
docker run --rm --network lm --env-file "$DIR/app.env" "$image" migrate

# --- 4. Restart -----------------------------------------------------------------
previous=$(cat "$DIR/current_tag" 2>/dev/null || echo none)
echo "$tag" > "$DIR/current_tag"
chmod 644 "$DIR/current_tag" # deploys before ticket 029 created it root only
log "restarting the app ($previous -> $tag)"
systemctl restart lifemanager

# --- 5. Health ------------------------------------------------------------------
# The app image is distroless (no curl), so check from a throwaway curl
# container on the same Docker network. Pull it first so the download does
# not eat into the timeout. The request goes straight to the container, not
# through CloudFront, so it carries the origin verify header itself.
docker pull --quiet curlimages/curl >/dev/null
deadline=$((SECONDS + HEALTH_TIMEOUT))
until docker run --rm --network lm curlimages/curl -fsS --max-time 3 \
  -H "X-Origin-Verify: $origin_verify_secret" \
  http://app:8080/api/v1/health; do
  if ((SECONDS >= deadline)); then
    log "FAILED: not healthy after ${HEALTH_TIMEOUT}s. Last app logs:" >&2
    journalctl -u lifemanager -n 50 --no-pager >&2 || true
    log "to roll back: sudo $0 $previous" >&2
    exit 1
  fi
  sleep 2
done
echo
log "healthy on $tag"
