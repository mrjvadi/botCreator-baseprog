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
DEPLOY_PROJECT="baseprog-admin"
DEPLOY_SERVICES="admin"
DEPLOY_HEALTH_URL="http://127.0.0.1:8091/healthz"
DEPLOY_IMAGE="baseprog-admin-admin:latest"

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

# --- Atomic deploy (LAW-BASEPROG-ADMIN-20, F2-P1-02/19) ---
# Layout on the server: $REMOTE_DIR/.env (never touched),
# $REMOTE_DIR/releases/<id> (immutable release trees),
# $REMOTE_DIR/current -> releases/<id> (atomic symlink flip),
# $REMOTE_DIR/backups (bounded volume backups). A deleted file in
# a new release never survives because the old tree is not reused.
case "$REMOTE_DIR" in
	/*) ;;
	*) echo "==> ABORTING: DEPLOY_REMOTE_DIR must be an absolute path"; exit 1 ;;
esac
case "$REMOTE_DIR" in
	*..*|*[!A-Za-z0-9/_.-]*) echo "==> ABORTING: DEPLOY_REMOTE_DIR has unsafe characters"; exit 1 ;;
esac

TMPTAR="$(mktemp /tmp/deploy-XXXXXX.tar.gz)"
trap 'rm -f "$TMPTAR"' EXIT

echo "==> Ensuring $REMOTE_DIR exists"
ssh_run "mkdir -p $REMOTE_DIR/releases $REMOTE_DIR/backups"

echo "==> Verifying required .env configuration on the server (values never printed)"
if ! validate_remote_env "${REQUIRED_ENV_SPECS[@]}"; then
	echo "==> ABORTING: $REMOTE_DIR/.env is missing or weak required configuration."
	echo "    Seed/fix it first (see README) — this script deliberately never writes it."
	exit 1
fi

echo "==> Packing $LOCAL_DIR (secrets excluded, .env.example included)"
# Explicit file list: .env and every .env.* except .env.example
# stay out, as do .git, keys, seeds and bus identity material.
(
	cd "$LOCAL_DIR"
	{
		find . \( -path './.git' -o -path './bus-secrets' -o -path './bin' -o -path './.claude' \) -prune -o \
			\( -type f -o -type l \) \
			! -name '.env' ! -name '.env.*' \
			! -name '*.pem' ! -name '*.key' ! -name '*.seed' \
			! -name 'id_rsa*' ! -name '*.session' ! -name '*.test' \
			-print
		if [ -f .env.example ]; then echo './.env.example'; fi
	} | LC_ALL=C sort -u | tar czf "$TMPTAR" -T -
)
TARSHA="$(sha256sum "$TMPTAR" | awk '{print $1}')"
RELEASE_ID="$(date -u +%Y%m%d%H%M%S)-${TARSHA%????????????????????????????????????????????????????????}"
echo "==> Release $RELEASE_ID sha256 $TARSHA"

REMOTE_TAR="$(ssh_run 'mktemp /tmp/deploy-XXXXXXXX.tar.gz')"
case "$REMOTE_TAR" in
	/tmp/deploy-*.tar.gz) ;;
	*) echo "==> ABORTING: unexpected remote temp path"; exit 1 ;;
esac
echo "==> Transferring to unpredictable remote temp file"
cat "$TMPTAR" | bash "$SERVER_SSH_WRAPPER" "cat > $REMOTE_TAR"

# One remote script under a deploy lock: verify checksum, extract
# the new release, back up volumes, tag the previous image, build,
# flip current, start, health-check, and roll back on failure.
REMOTE_SCRIPT="$(cat <<REMOTE
set -euo pipefail
REMOTE_DIR="$REMOTE_DIR"
RELEASE_ID="$RELEASE_ID"
TARSHA="$TARSHA"
REMOTE_TAR="$REMOTE_TAR"
PROJECT="$DEPLOY_PROJECT"
SERVICES="$DEPLOY_SERVICES"
HEALTH_URL="$DEPLOY_HEALTH_URL"
IMAGE="$DEPLOY_IMAGE"
exec 9>"\$REMOTE_DIR/.deploy.lock"
if ! flock -n 9; then
	echo "!! another deploy holds the lock"
	exit 1
fi
trap 'rm -f "\$REMOTE_TAR"' EXIT
echo "\$TARSHA  \$REMOTE_TAR" | sha256sum -c -
RELEASE_DIR="\$REMOTE_DIR/releases/\$RELEASE_ID"
mkdir -p "\$RELEASE_DIR"
tar xzf "\$REMOTE_TAR" -C "\$RELEASE_DIR" --exclude='.env' --exclude='.env.local'
ln -sfn "\$REMOTE_DIR/.env" "\$RELEASE_DIR/.env"
PREVIOUS="\$(readlink "\$REMOTE_DIR/current" || true)"
# Bounded backup of persistent volumes before switching. A failed
# or missing backup aborts BEFORE the current symlink flips and
# before build/start (round 2): backup failure is never swallowed.
if [ ! -x "\$RELEASE_DIR/scripts/backup.sh" ]; then
	echo "!! backup script missing; aborting before switch, current unchanged"
	exit 1
fi
if ! BACKUP_DIR="\$REMOTE_DIR/backups" COMPOSE_PROJECT="\$PROJECT" \
	bash "\$RELEASE_DIR/scripts/backup.sh"; then
	echo "!! backup failed; aborting before switch, current unchanged"
	exit 1
fi
if docker image inspect "\$IMAGE" >/dev/null 2>&1; then
	docker image tag "\$IMAGE" "\${IMAGE%:*}:previous"
fi
cd "\$RELEASE_DIR"
docker compose -p "\$PROJECT" -f docker-compose.yml -f docker-compose.server.yml build \$SERVICES
ln -sfn "\$RELEASE_DIR" "\$REMOTE_DIR/current.tmp"
mv -Tf "\$REMOTE_DIR/current.tmp" "\$REMOTE_DIR/current"
if ! docker compose -p "\$PROJECT" -f docker-compose.yml -f docker-compose.server.yml up -d --no-deps \$SERVICES; then
	echo "!! up failed; rolling back"
	rollback=1
else
	rollback=0
	healthy=0
	for i in \$(seq 1 30); do
		if curl -fsS -m 3 "\$HEALTH_URL" >/dev/null 2>&1 || wget -qO- -T 3 "\$HEALTH_URL" >/dev/null 2>&1; then
			healthy=1; break
		fi
		sleep 2
	done
	if [ "\$healthy" -ne 1 ]; then
		echo "!! health check failed; rolling back"
		rollback=1
	fi
fi
if [ "\$rollback" -eq 1 ]; then
	if [ -n "\$PREVIOUS" ] && [ -d "\$PREVIOUS" ]; then
		if docker image inspect "\${IMAGE%:*}:previous" >/dev/null 2>&1; then
			docker image tag "\${IMAGE%:*}:previous" "\$IMAGE"
		fi
		ln -sfn "\$PREVIOUS" "\$REMOTE_DIR/current.tmp"
		mv -Tf "\$REMOTE_DIR/current.tmp" "\$REMOTE_DIR/current"
		cd "\$PREVIOUS"
		docker compose -p "\$PROJECT" -f docker-compose.yml -f docker-compose.server.yml up -d --no-deps \$SERVICES || true
	fi
	exit 1
fi
# Prune old releases, keep the newest 3 plus current and previous.
cd "\$REMOTE_DIR/releases"
ls -1t | tail -n +4 | while read -r old; do
	[ "\$REMOTE_DIR/releases/\$old" = "\$(readlink "\$REMOTE_DIR/current")" ] && continue
	[ "\$REMOTE_DIR/releases/\$old" = "\$PREVIOUS" ] && continue
	rm -rf "\$REMOTE_DIR/releases/\$old"
done
echo "==> Deploy OK: \$RELEASE_ID healthy"
REMOTE
)"
printf '%s\n' "$REMOTE_SCRIPT" | bash "$SERVER_SSH_WRAPPER" "bash -s"
