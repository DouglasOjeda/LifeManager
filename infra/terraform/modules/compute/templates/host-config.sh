#!/bin/bash
# Configure the app server: Docker network, Caddyfile, systemd services and
# timers. Safe to run again: it rewrites every file and restarts what changed.
#
#   sudo /opt/lifemanager/host-config.sh <api domain> <image repo>
#
# Runs on first boot (user_data.sh.tftpl calls it) and on the running server
# whenever modules/compute/scripts/push-host-config.sh is run from a laptop,
# because Terraform ignores user data changes on an existing instance.
#
# Expects deploy.sh and backup.sh to be in /opt/lifemanager already (both
# callers copy them there first). Docker must be installed.
set -euo pipefail

api_domain=${1:-}
image_repo=${2:-}
if [[ ! $api_domain =~ ^[a-z0-9.-]+$ || ! $image_repo =~ ^[a-z0-9./-]+$ ]]; then
  echo "usage: $0 <api domain> <image repo>" >&2
  exit 2
fi

DIR=/opt/lifemanager
REGION=us-east-1
# Created by modules/monitoring. The instance role may write to these two.
LOG_GROUP_APP=/lifemanager/prod/app
LOG_GROUP_CADDY=/lifemanager/prod/caddy

log() { echo "host-config: $*"; }

# --- 1. Docker network ------------------------------------------------------

# Caddy, the app and deploy.sh's throwaway containers share this network
# and find each other by container name (app:8080).
docker network inspect lm >/dev/null 2>&1 || docker network create lm

# --- 2. Caddyfile -----------------------------------------------------------

mkdir -p "$DIR" /opt/caddy/data /opt/caddy/config

cat > "$DIR/Caddyfile" <<CADDYFILE
{
	servers {
		# Requests arrive from CloudFront, which puts the viewer's IP at
		# the end of X-Forwarded-For. By default Caddy throws that header
		# away and sends only its own peer (the CloudFront edge). Trusting
		# every peer makes Caddy append the edge instead, so the Go server
		# sees "..., viewer, edge" and reads the viewer from the second
		# entry from the right. See clientIP in
		# api/internal/platform/server/server.go.
		trusted_proxies static 0.0.0.0/0 ::/0
	}
}

$api_domain {
	reverse_proxy app:8080
}
CADDYFILE

# --- 3. Services: Caddy and the app -----------------------------------------

# Both containers log through Docker's awslogs driver to CloudWatch Logs.
# mode=non-blocking: a slow or unreachable CloudWatch never makes the app
# wait to write a log line; Docker buffers up to 4 MB and drops the oldest
# lines past that. systemd still sees the output too (docker run stays
# attached), so journalctl -u lifemanager keeps working on the server.
awslogs() {
  echo "--log-driver awslogs --log-opt awslogs-region=$REGION --log-opt awslogs-group=$1 --log-opt awslogs-stream=$2 --log-opt mode=non-blocking --log-opt max-buffer-size=4m"
}

# /opt/caddy/data holds the Let's Encrypt account and certificates. Keeping
# it on the host means a restart reuses the certificate instead of asking
# for a new one (Let's Encrypt rate limits repeated requests).
cat > /etc/systemd/system/caddy.service <<UNIT
[Unit]
Description=Caddy: HTTPS for the API (Let's Encrypt) in front of the app container
Requires=docker.service
After=docker.service network-online.target
Wants=network-online.target

[Service]
ExecStartPre=-/usr/bin/docker rm -f caddy
ExecStart=/usr/bin/docker run --rm --name caddy --network lm \\
  $(awslogs "$LOG_GROUP_CADDY" caddy) \\
  -p 80:80 -p 443:443 \\
  -v $DIR/Caddyfile:/etc/caddy/Caddyfile:ro \\
  -v /opt/caddy/data:/data \\
  -v /opt/caddy/config:/config \\
  caddy:2
ExecStop=/usr/bin/docker stop caddy
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
UNIT

# Runs the image tag in /opt/lifemanager/current_tag, which deploy.sh writes.
# Until the first deploy that file does not exist, and the condition below
# skips the service instead of letting it fail in a restart loop.
# In the written unit the tag part reads $$(cat .../current_tag): $$ is
# systemd's escape for a literal $, so sh does the command substitution
# when the service starts. (Here it is written \$\$ so bash leaves it.)
cat > /etc/systemd/system/lifemanager.service <<UNIT
[Unit]
Description=LifeManager API container
Requires=docker.service
After=docker.service network-online.target caddy.service
Wants=network-online.target
ConditionPathExists=$DIR/current_tag

[Service]
ExecStartPre=-/usr/bin/docker rm -f app
ExecStart=/bin/sh -c 'exec /usr/bin/docker run --rm --name app --network lm $(awslogs "$LOG_GROUP_APP" app) --env-file $DIR/app.env $image_repo:\$\$(cat $DIR/current_tag)'
ExecStop=/usr/bin/docker stop app
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
UNIT

# --- 4. Weekly database backup ----------------------------------------------

# backup.sh dumps the database with pg_dump and uploads it to the backups
# bucket. Persistent=true runs a missed backup at the next boot if the
# server was off on Sunday morning.
cat > /etc/systemd/system/lifemanager-backup.service <<UNIT
[Unit]
Description=LifeManager: pg_dump of the prod database to S3
Requires=docker.service
After=docker.service network-online.target
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=$DIR/backup.sh
UNIT

cat > /etc/systemd/system/lifemanager-backup.timer <<'UNIT'
[Unit]
Description=LifeManager: weekly database backup, Sundays 3:00 am Central

[Timer]
OnCalendar=Sun *-*-* 03:00:00 America/Chicago
Persistent=true

[Install]
WantedBy=timers.target
UNIT

# --- 5. Weekly reboot, only when updates need it ----------------------------

# dnf-automatic installs security updates every day but never reboots, so a
# new kernel waits. Once a week, after the backup, reboot if
# `dnf needs-restarting -r` says so (exit 1). Caddy and the app start again
# on their own; the API is down for a minute or two at 4:30 am.
rpm -q dnf-plugins-core >/dev/null || dnf install -y dnf-plugins-core

cat > "$DIR/reboot-if-needed.sh" <<'SCRIPT'
#!/bin/bash
# Reboot if installed updates (kernel, glibc, systemd) need it.
if dnf needs-restarting -r; then
  echo "reboot-if-needed: no reboot needed"
  exit 0
fi
echo "reboot-if-needed: rebooting to finish updates"
systemctl reboot
SCRIPT
chmod 750 "$DIR/reboot-if-needed.sh"

cat > /etc/systemd/system/lifemanager-reboot-if-needed.service <<UNIT
[Unit]
Description=LifeManager: reboot if installed updates need it

[Service]
Type=oneshot
ExecStart=$DIR/reboot-if-needed.sh
UNIT

cat > /etc/systemd/system/lifemanager-reboot-if-needed.timer <<'UNIT'
[Unit]
Description=LifeManager: weekly reboot check, Sundays 4:30 am Central

[Timer]
OnCalendar=Sun *-*-* 04:30:00 America/Chicago

[Install]
WantedBy=timers.target
UNIT

# --- 6. Start ---------------------------------------------------------------

chmod 750 "$DIR/deploy.sh" "$DIR/backup.sh"

systemctl daemon-reload
systemctl enable caddy.service lifemanager.service
systemctl enable --now lifemanager-backup.timer lifemanager-reboot-if-needed.timer

# Restart so a changed unit (for example the log driver) takes effect.
# Caddy reuses its certificate from /opt/caddy/data.
systemctl restart caddy.service
if [[ -f $DIR/current_tag ]]; then
  systemctl restart lifemanager.service
fi

log "done"
systemctl list-timers 'lifemanager-*' --no-pager
