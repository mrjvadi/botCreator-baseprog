#!/usr/bin/env bash
set -euo pipefail
# Restore one volume archive made by backup.sh (ADMIN-20).
# Usage: bash scripts/restore.sh <volume-name> <archive.tar.gz>
# The checksum sidecar is verified first; a mismatch aborts.
# Stop the owning service before restoring its volume.
VOLUME="${1:?usage: restore.sh <volume-name> <archive.tar.gz>}"
ARCHIVE="${2:?usage: restore.sh <volume-name> <archive.tar.gz>}"
COMPOSE_PROJECT="${COMPOSE_PROJECT:-baseprog-admin}"
case "$VOLUME" in
	*[!A-Za-z0-9_-]*) echo "restore: unsafe volume name"; exit 1 ;;
esac
if [ -f "$ARCHIVE.sha256" ]; then
	(cd "$(dirname "$ARCHIVE")" && sha256sum -c "$(basename "$ARCHIVE").sha256")
fi
full="${COMPOSE_PROJECT}_${VOLUME}"
docker volume create "$full" >/dev/null
docker run --rm -v "$full:/data" -v "$(cd "$(dirname "$ARCHIVE")" && pwd):/backup:ro" \
	alpine:3.20 sh -c "rm -rf /data/* /data/.[!.]* 2>/dev/null; tar xzf /backup/$(basename "$ARCHIVE") -C /data"
echo "restore: $ARCHIVE -> $full"
