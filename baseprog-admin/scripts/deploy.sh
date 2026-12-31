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
	--exclude='bus-secrets'
	--exclude='*.seed'
	--exclude='*.test'
	--exclude='.claude'
)

# Everything the panel operation needs: the TLS bus URL, strong
# operator keys, and the exact admin-panel identity bundle. The
# removed shared tokens and plaintext override must be absent.
# Missing/weak aborts before packing/building instead of a green
# deploy whose operations all fail closed (LAW-BASEPROG-AUTH-08,
# LAW-BASEPROG-INTERNAL-12).
REQUIRED_ENV_SPECS=(
	"tlsurl:NATS_URL"
	"keylist:ADMIN_API_KEYS"
	"identitypanel:BASEPROG_BUS_IDENTITY_DIR_HOST"
	"absent:BASEPROG_ADMIN_TOKEN"
	"absent:BASEPROG_INTERNAL_TOKEN"
	"absent:BASEPROG_BUS_ALLOW_PLAINTEXT_LOOPBACK"
)

# Required-configuration gate (LAW-BASEPROG-AUTH-08): runs ON the server
# against its existing .env before anything is packed, transferred, or
# built, and never prints a value. A sample/placeholder/short credential
# or a missing mandatory setting aborts the deploy here instead of
# producing a green deploy whose operations all fail closed.
# Specs: strong:NAME (>=32 chars, no placeholder), keylist:NAME
# (comma list of key:... with each key strong), plain:NAME (non-empty),
# equals:NAME=VALUE, tlsurl:NAME, absent:NAME, and
# identityapp/identitypanel:NAME (exact seed bundle on the server;
# file names and modes only, never seed values).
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

check_absent() {
	if [ -n "$(get "$1")" ]; then
		echo "    !! $1 is removed and must be unset"
		fail=1
	fi
}
check_tls_url() {
	v="$(get "$1")"
	case "$v" in
	tls://*) ;;
	*)
		echo "    !! $1 must be a tls:// bus URL"
		fail=1
		return
		;;
	esac
	case "$v" in
	*'@'*|*'?'*|*'#'*|*','*|*';'*)
		echo "    !! $1 must not contain credentials, query, fragment, or multiple hosts"
		fail=1
		;;
	esac
}
check_identity_bundle() {
	kind="$1"; name="$2"; bundle_dir="$(get "$name")"
	if [ "$kind" = "identityapp" ]; then
		required="platform traffic currency news movies music jokes fortune weather dictionary translation telegram cdn chart"
	else
		required="admin-panel"
	fi
	if [ -z "$bundle_dir" ] || [ ! -d "$bundle_dir" ]; then
		echo "    !! $name must point to an existing identity bundle directory"
		fail=1
		return
	fi
	for id in $required; do
		seed_file="$bundle_dir/$id.seed"
		if [ ! -f "$seed_file" ]; then
			echo "    !! identity bundle is missing $id.seed"
			fail=1
		else
			perm="$(stat -c %a "$seed_file" 2>/dev/null || echo 777)"
			if [ $((8#$perm & 8#077)) -ne 0 ]; then
				echo "    !! identity bundle seed $id.seed must not be group/world accessible"
				fail=1
			fi
		fi
	done
	for seed_file in "$bundle_dir"/*.seed; do
		[ -e "$seed_file" ] || continue
		base="$(basename "$seed_file" .seed)"
		case " $required " in
		*" $base "*) ;;
		*)
			echo "    !! identity bundle contains unexpected seed $base.seed"
			fail=1
			;;
		esac
	done
	for public_file in registry.json ca.pem; do
		if [ ! -f "$bundle_dir/$public_file" ]; then
			echo "    !! identity bundle is missing $public_file"
			fail=1
		fi
	done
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
	absent)
		check_absent "$rest"
		;;
	tlsurl)
		check_tls_url "$rest"
		;;
	identityapp|identitypanel)
		check_identity_bundle "$kind" "$rest"
		;;
	esac
done
exit "$fail"
VALIDATOR
)
	printf '%s\n' "$validator" | bash "$SERVER_SSH_WRAPPER" "bash -s -- '$REMOTE_DIR' $*"
}

TMPTAR="$(mktemp /tmp/baseprog-admin-deploy-XXXXXX.tar.gz)"
trap 'rm -f "$TMPTAR"' EXIT

echo "==> Ensuring $REMOTE_DIR exists"
ssh_run "mkdir -p $REMOTE_DIR"

echo "==> Verifying required .env configuration on the server (values never printed)"
if ! validate_remote_env "${REQUIRED_ENV_SPECS[@]}"; then
	echo "==> ABORTING: $REMOTE_DIR/.env is missing or weak required configuration."
	echo "    Seed/fix it first (see .env.example) — this script deliberately never writes it."
	exit 1
fi

echo "==> Packing $LOCAL_DIR (secrets excluded) into $TMPTAR"
tar czf "$TMPTAR" "${EXCLUDES[@]}" -C "$LOCAL_DIR" .

echo "==> Transferring"
cat "$TMPTAR" | bash "$SERVER_SSH_WRAPPER" "cat > /tmp/baseprog-admin-deploy.tar.gz"

echo "==> Extracting on server (still excluding .env — defense in depth)"
ssh_run "cd $REMOTE_DIR && tar xzf /tmp/baseprog-admin-deploy.tar.gz --exclude='.env' --exclude='.env.*' && rm -f /tmp/baseprog-admin-deploy.tar.gz"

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
