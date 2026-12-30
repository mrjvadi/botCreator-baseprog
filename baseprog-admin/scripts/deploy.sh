#!/usr/bin/env bash
set -euo pipefail

# scripts/deploy.sh — sync this repo to the production server and bring
# the admin panel up there, via Docker Compose. Same safety pattern as
# baseProg's own scripts/deploy.sh (own repo, same reasoning): the remote
# .env is never touched by the sync path, in either direction. This
# script assumes a valid .env already exists on the server (see
# .env.example and the README) — seeding it is deliberately not this
# script's job.
#
# This deploys to the SAME server as baseProg (192.0.2.1 — migrated
# off the old, memory-constrained 192.0.2.1 after a real incident
# there: a handful of overlapping deploy builds exhausted its RAM+swap)
# but its own directory, its own container, independent of baseProg's own
# deploy — that independence is the whole point of this being a separate
# repo.
#
# Usage: bash scripts/deploy.sh

SERVER_SSH_WRAPPER="${DEPLOY_SSH_WRAPPER:-$HOME/.deploy/ssh.sh}"
REMOTE_DIR="${DEPLOY_REMOTE_DIR:-/opt/baseprog-admin}"
LOCAL_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE="docker compose -f docker-compose.yml -f docker-compose.server.yml"

ssh_run() { bash "$SERVER_SSH_WRAPPER" "$1"; }

EXCLUDES=(
	--exclude='.git'
	--exclude='.env'
	--exclude='.env.*'
	--exclude='*.pem'
	--exclude='*.key'
	--exclude='id_rsa*'
	--exclude='bin'
	--exclude='*.test'
	--exclude='.claude'
)

REQUIRED_ENV_KEYS=(NATS_URL ADMIN_API_KEYS)

TMPTAR="$(mktemp /tmp/baseprog-admin-deploy-XXXXXX.tar.gz)"
trap 'rm -f "$TMPTAR"' EXIT

echo "==> Packing $LOCAL_DIR (secrets excluded) into $TMPTAR"
tar czf "$TMPTAR" "${EXCLUDES[@]}" -C "$LOCAL_DIR" .

echo "==> Ensuring $REMOTE_DIR exists"
ssh_run "mkdir -p $REMOTE_DIR"

echo "==> Transferring"
cat "$TMPTAR" | bash "$SERVER_SSH_WRAPPER" "cat > /tmp/baseprog-admin-deploy.tar.gz"

echo "==> Extracting on server (still excluding .env — defense in depth)"
ssh_run "cd $REMOTE_DIR && tar xzf /tmp/baseprog-admin-deploy.tar.gz --exclude='.env' --exclude='.env.*' && rm -f /tmp/baseprog-admin-deploy.tar.gz"

echo "==> Verifying required .env keys are present, non-empty"
FAILED=0
for key in "${REQUIRED_ENV_KEYS[@]}"; do
	if ! ssh_run "grep -qE '^${key}=.+' $REMOTE_DIR/.env 2>/dev/null"; then
		echo "    !! ${key} is missing or empty in the server's .env"
		FAILED=1
	fi
done
if [ "$FAILED" -ne 0 ]; then
	echo "==> ABORTING: $REMOTE_DIR/.env is missing required keys."
	echo "    Seed it first (see README) — this script deliberately never writes it."
	exit 1
fi

echo "==> Building the admin image and starting the panel"
# One combined remote command, retried as a whole on failure — not two
# separate ssh_run calls. Mirrors the same fix in baseProg's own
# scripts/deploy.sh: this SSH connection can drop during the quiet `go
# build` step (an idle-connection timeout, not a real build failure — the
# remote dockerd owns the build independent of this SSH session and keeps
# going after the client disconnects), so retrying the *combined* command
# means a dropped connection after a successful build just replays as
# "build: CACHED" and falls straight through to `up -d`.
DEPLOY_STEP="cd $REMOTE_DIR && $COMPOSE build admin && $COMPOSE up -d admin"
MAX_ATTEMPTS=3
attempt=1
until ssh_run "$DEPLOY_STEP"; do
	if [ "$attempt" -ge "$MAX_ATTEMPTS" ]; then
		echo "==> ABORTING: build/up failed after $MAX_ATTEMPTS attempts (see output above — a real build failure won't be fixed by retrying again)."
		exit 1
	fi
	attempt=$((attempt + 1))
	echo "==> SSH session dropped or the command failed — retrying (attempt $attempt/$MAX_ATTEMPTS) in 5s"
	sleep 5
done

echo "==> Deploy OK."
