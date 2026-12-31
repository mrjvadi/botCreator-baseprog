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

# Telegram notification is optional (currently disabled on purpose), so
# it is deliberately not in this required list. Everything the deployed
# operation actually needs is: strong legacy keys, both shared tokens,
# and the admin-NATS gate pair — without any of them the panel/admin
# operations are guaranteed to fail closed, so the deploy must abort
# before building instead of reporting success (LAW-BASEPROG-AUTH-08).
REQUIRED_ENV_SPECS=(
	"keylist:API_KEYS"
	"strong:BASEPROG_ADMIN_TOKEN"
	"strong:BASEPROG_INTERNAL_TOKEN"
	"equals:BASEPROG_ENABLE_ADMIN_NATS=1"
	"plain:NATS_CREDS_FILE"
)

# Required-configuration gate (LAW-BASEPROG-AUTH-08): runs ON the server
# against its existing .env before anything is packed, transferred, or
# built, and never prints a value. A sample/placeholder/short credential
# or a missing mandatory setting aborts the deploy here instead of
# producing a green deploy whose operations all fail closed.
# Specs: strong:NAME (>=32 chars, no placeholder), keylist:NAME
# (comma list of key:... with each key strong), plain:NAME (non-empty),
# equals:NAME=VALUE.
validate_remote_env() {
	local validator
	validator=$(cat <<'VALIDATOR'
dir="$1"; shift
env_file="$dir/.env"
fail=0
if [ ! -f "$env_file" ]; then
	echo "    !! $env_file does not exist"
	exit 1
fi
get() {
	sed -n "s/^$1=//p" "$env_file" | tail -n 1 | tr -d '\r' | sed -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'$//"
}
check_strong_value() {
	name="$1"; v="$2"
	lower=$(printf '%s' "$v" | tr 'A-Z' 'a-z')
	case "$lower" in
	*example*|*sample*|*change-me*|*placeholder*|*replace*|*your-*|*your_*|*todo*|*xxxx*)
		echo "    !! $name looks like a placeholder/sample value"
		fail=1
		return
		;;
	esac
	if [ "${#v}" -lt 32 ]; then
		echo "    !! $name is missing or shorter than 32 characters"
		fail=1
	fi
}
for spec in "$@"; do
	kind="${spec%%:*}"
	rest="${spec#*:}"
	case "$kind" in
	strong)
		check_strong_value "$rest" "$(get "$rest")"
		;;
	keylist)
		v="$(get "$rest")"
		if [ -z "$v" ]; then
			echo "    !! $rest is missing or empty"
			fail=1
		else
			old_ifs="$IFS"; IFS=','
			for pair in $v; do
				key="${pair%%:*}"
				key=$(printf '%s' "$key" | tr -d ' \t')
				check_strong_value "$rest" "$key"
			done
			IFS="$old_ifs"
		fi
		;;
	plain)
		if [ -z "$(get "$rest")" ]; then
			echo "    !! $rest is missing or empty"
			fail=1
		fi
		;;
	equals)
		name="${rest%%=*}"; want="${rest#*=}"
		if [ "$(get "$name")" != "$want" ]; then
			echo "    !! $name must be set to $want"
			fail=1
		fi
		;;
	esac
done
exit "$fail"
VALIDATOR
)
	printf '%s\n' "$validator" | bash "$SERVER_SSH_WRAPPER" "bash -s -- '$REMOTE_DIR' $*"
}

TMPTAR="$(mktemp /tmp/baseprog-deploy-XXXXXX.tar.gz)"
trap 'rm -f "$TMPTAR"' EXIT

echo "==> Ensuring $REMOTE_DIR exists"
ssh_run "mkdir -p $REMOTE_DIR"

echo "==> Verifying required .env configuration on the server (values never printed)"
if ! validate_remote_env "${REQUIRED_ENV_SPECS[@]}"; then
	echo "==> ABORTING: $REMOTE_DIR/.env is missing or weak required configuration."
	echo "    Seed/fix it first (see README) — this script deliberately never writes it."
	exit 1
fi

echo "==> Packing $LOCAL_DIR (secrets excluded) into $TMPTAR"
tar czf "$TMPTAR" "${EXCLUDES[@]}" -C "$LOCAL_DIR" .

echo "==> Transferring"
cat "$TMPTAR" | bash "$SERVER_SSH_WRAPPER" "cat > /tmp/baseprog-deploy.tar.gz"

echo "==> Extracting on server (still excluding .env — defense in depth)"
ssh_run "cd $REMOTE_DIR && tar xzf /tmp/baseprog-deploy.tar.gz --exclude='.env' --exclude='.env.*' && rm -f /tmp/baseprog-deploy.tar.gz"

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
