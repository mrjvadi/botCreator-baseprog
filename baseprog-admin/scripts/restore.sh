#!/usr/bin/env bash
set -euo pipefail
# Restore one volume archive made by backup.sh (ADMIN-20).
# Usage: bash scripts/restore.sh <volume-name> <archive.tar.gz>
# The checksum sidecar is REQUIRED (round 2): an archive
# without its .sha256 sidecar is rejected before any volume is
# created or written, and a mismatch aborts the same way.
# Stop the owning service before restoring its volume.
VOLUME="${1:?usage: restore.sh <volume-name> <archive.tar.gz>}"
ARCHIVE="${2:?usage: restore.sh <volume-name> <archive.tar.gz>}"
COMPOSE_PROJECT="${COMPOSE_PROJECT:-baseprog-admin}"
case "$VOLUME" in
	*[!A-Za-z0-9_-]*) echo "restore: unsafe volume name"; exit 1 ;;
esac
if [ ! -f "$ARCHIVE" ]; then
	echo "restore: archive $ARCHIVE does not exist"
	exit 1
fi
if [ ! -f "$ARCHIVE.sha256" ]; then
	echo "restore: checksum sidecar $ARCHIVE.sha256 is required; refusing unverified archive"
	exit 1
fi
(cd "$(dirname "$ARCHIVE")" && sha256sum -c "$(basename "$ARCHIVE").sha256")
full="${COMPOSE_PROJECT}_${VOLUME}"
docker volume create "$full" >/dev/null
docker run --rm -v "$full:/data" -v "$(cd "$(dirname "$ARCHIVE")" && pwd):/backup:ro" \
	alpine:3.20 sh -c "rm -rf /data/* /data/.[!.]* 2>/dev/null; tar xzf /backup/$(basename "$ARCHIVE") -C /data"
echo "restore: $ARCHIVE -> $full"
