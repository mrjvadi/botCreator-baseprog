#!/usr/bin/env bash
set -euo pipefail
# Bounded volume backup (LAW-BASEPROG-ADMIN-20, F2-P1-05).
# Backups count toward the 2 GB per-service disk cap
# (LAW-BASEPROG-DISK-01): only BACKUP_KEEP (default 2) newest
# archives per volume are kept, older ones are pruned.
BACKUP_DIR="${BACKUP_DIR:-./backups}"
COMPOSE_PROJECT="${COMPOSE_PROJECT:-baseprog}"
BACKUP_KEEP="${BACKUP_KEEP:-2}"
VOLUMES="${BACKUP_VOLUMES:-mongo-data dragonfly-data nats-data cdn-data es-data}"
mkdir -p "$BACKUP_DIR"
stamp="$(date -u +%Y%m%d%H%M%S)"
made=0
for vol in $VOLUMES; do
	full="${COMPOSE_PROJECT}_${vol}"
	if ! docker volume inspect "$full" >/dev/null 2>&1; then
		echo "backup: volume $full does not exist, skipped"
		continue
	fi
	out="$BACKUP_DIR/${vol}-${stamp}.tar.gz"
	docker run --rm -v "$full:/data:ro" -v "$(cd "$BACKUP_DIR" && pwd):/backup" \
		alpine:3.20 tar czf "/backup/$(basename "$out")" -C /data .
	sha256sum "$out" > "$out.sha256"
	echo "backup: $out"
	made=$((made + 1))
	# Prune to the bounded keep count.
	ls -1t "$BACKUP_DIR/${vol}-"*.tar.gz 2>/dev/null | tail -n +"$((BACKUP_KEEP + 1))" | while read -r old; do
		rm -f "$old" "$old.sha256"
	done
done
echo "backup: $made volume archive(s) in $BACKUP_DIR"
