#!/usr/bin/env bash
set -euo pipefail

# scripts/deploy.sh — sync this repo to the production server and bring
# the stack up there, via Docker Compose. Mirrors the safety pattern
# established in the sibling antispam project's scripts/deploy-sync.sh
# after a real incident there (a blind sync overwrote the server's real
# secrets): the remote .env is never touched by the sync path, in either
# direction — not packed on this end, not extracted from the tarball on
# the server end, even though it's already excluded at the source. This
# script assumes a valid .env already exists on the server (see the
# project's README for the one-time, out-of-band way to seed it — it is
# deliberately not this script's job, so this script stays safe to rerun
# any time without ever being the thing that could ship a secret).
#
# NATS is shared with other projects on this server (baseProg's own
# `nats` service in docker-compose.yml is intentionally never started
# here — see docker-compose.server.yml) — so this script starts an
# explicit service list, not "up -d" bare.
#
# Usage: bash scripts/deploy.sh

SERVER_SSH_WRAPPER="${DEPLOY_SSH_WRAPPER:-$HOME/.deploy/ssh.sh}"
REMOTE_DIR="${DEPLOY_REMOTE_DIR:-/opt/baseprog}"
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
	--exclude='*.session'
	--exclude='bin'
	--exclude='*.test'
	--exclude='.claude'
)

# Telegram notification is optional (currently disabled on purpose — see
# TELEGRAM_BOT_TOKEN/TELEGRAM_CHAT_ID commented out in the server's .env —
# the price notifier just logs "disabled" and runs without it), so it's
# deliberately not in this required list. API_KEYS is the one thing every
# deploy genuinely cannot run without (the CDN raw listener's /upload and
# every other authenticated endpoint depend on it).
REQUIRED_ENV_KEYS=(API_KEYS)

TMPTAR="$(mktemp /tmp/baseprog-deploy-XXXXXX.tar.gz)"
trap 'rm -f "$TMPTAR"' EXIT

echo "==> Packing $LOCAL_DIR (secrets excluded) into $TMPTAR"
tar czf "$TMPTAR" "${EXCLUDES[@]}" -C "$LOCAL_DIR" .

echo "==> Ensuring $REMOTE_DIR exists"
ssh_run "mkdir -p $REMOTE_DIR"

echo "==> Transferring"
cat "$TMPTAR" | bash "$SERVER_SSH_WRAPPER" "cat > /tmp/baseprog-deploy.tar.gz"

echo "==> Extracting on server (still excluding .env — defense in depth)"
ssh_run "cd $REMOTE_DIR && tar xzf /tmp/baseprog-deploy.tar.gz --exclude='.env' --exclude='.env.*' && rm -f /tmp/baseprog-deploy.tar.gz"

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

echo "==> Building the app image and starting the stack"
# One combined remote command, retried as a whole on failure — not two
# separate ssh_run calls. This SSH connection has repeatedly (observed
# live, more than once) dropped specifically during the quiet `go build`
# step inside the image build — an idle-connection timeout, not a real
# build failure: the remote dockerd owns the build independent of this
# SSH session, so it keeps running and completes even after the client
# disconnects. Retrying the *combined* command means a dropped connection
# after a successful build just replays as "build: CACHED" and falls
# straight through to `up -d`, exactly the manual recovery this script
# used to require (reconnect, check if the image is newer than the
# running container, run `up -d` by hand).
# --no-deps: without it, Compose still auto-starts "nats" as an implied
# dependency of "app" (depends_on lists merge across -f files rather than
# being replaced by the override), even though it's left out of this list
# on purpose and app's NATS_URL already points at antispam's shared NATS.
DEPLOY_STEP="cd $REMOTE_DIR && $COMPOSE build app && $COMPOSE up -d --no-deps dragonfly mongo app"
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
