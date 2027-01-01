#!/usr/bin/env bash
set -euo pipefail
# Bounded volume backup (LAW-BASEPROG-ADMIN-20, F2-P1-05, round 2).
# Backups count toward the 2 GB per-service disk cap
# (LAW-BASEPROG-DISK-01): only BACKUP_KEEP (default 2) newest
# archives per volume are kept. Fail-closed BEFORE writing: each
# existing volume is measured, the archives that stay after pruning
# are summed, and a new archive whose worst-case size (the measured
# volume size plus margin) would push volume + kept + new over
# BACKUP_DISK_CAP_BYTES (default 2000000000), over the per-archive
# BACKUP_MAX_BYTES budget, or past the free-disk floor is refused
# and nothing is written. With mongo near the cap the backup is
# refused, never written past the cap; freeing space or moving
# backups off the service disk is an owner operation.
BACKUP_DIR="${BACKUP_DIR:-./backups}"
COMPOSE_PROJECT="${COMPOSE_PROJECT:-baseprog}"
BACKUP_KEEP="${BACKUP_KEEP:-2}"
VOLUMES="${BACKUP_VOLUMES:-mongo-data dragonfly-data nats-data cdn-data es-data}"
DISK_CAP_BYTES="${BACKUP_DISK_CAP_BYTES:-2000000000}"
MAX_ARCHIVE_BYTES="${BACKUP_MAX_BYTES:-$DISK_CAP_BYTES}"
MIN_FREE_BYTES="${BACKUP_MIN_FREE_BYTES:-0}"
for n in "$BACKUP_KEEP" "$DISK_CAP_BYTES" "$MAX_ARCHIVE_BYTES" "$MIN_FREE_BYTES"; do
	case "$n" in ''|*[!0-9]*) echo "backup: numeric limits must be non-negative integers"; exit 1 ;; esac
done
if [ "$BACKUP_KEEP" -lt 1 ]; then echo "backup: BACKUP_KEEP must be at least 1"; exit 1; fi
mkdir -p "$BACKUP_DIR"
stamp="$(date -u +%Y%m%d%H%M%S)"
made=0
file_bytes() { wc -c < "$1" | tr -d ' '; }
for vol in $VOLUMES; do
	full="${COMPOSE_PROJECT}_${vol}"
	if ! docker volume inspect "$full" >/dev/null 2>&1; then
		echo "backup: volume $full does not exist, skipped"
		continue
	fi
	# Measure the volume first; an unmeasurable volume is refused,
	# never backed up blind.
	vol_bytes="$(docker run --rm -v "$full:/data:ro" alpine:3.20 du -sb /data | awk '{print $1}')"
	case "$vol_bytes" in ''|*[!0-9]*) echo "backup: cannot measure volume $full; refusing"; exit 1 ;; esac
	# Worst-case archive estimate: uncompressed size + 1 percent + 1 MiB.
	estimate=$((vol_bytes + vol_bytes / 100 + 1048576))
	# Bytes that stay after pruning to BACKUP_KEEP (newest KEEP-1 old).
	kept=0
	count=0
	for old in $(ls -1t "$BACKUP_DIR/${vol}-"*.tar.gz 2>/dev/null); do
		count=$((count + 1))
		if [ "$count" -lt "$BACKUP_KEEP" ]; then
			kept=$((kept + $(file_bytes "$old")))
			[ -f "$old.sha256" ] && kept=$((kept + $(file_bytes "$old.sha256")))
		fi
	done
	if [ "$estimate" -gt "$MAX_ARCHIVE_BYTES" ]; then
		echo "backup: refusing $vol: estimated archive $estimate bytes over budget $MAX_ARCHIVE_BYTES; nothing written"
		exit 1
	fi
	total=$((vol_bytes + kept + estimate))
	if [ "$total" -gt "$DISK_CAP_BYTES" ]; then
		echo "backup: refusing $vol: volume $vol_bytes + kept backups $kept + new estimate $estimate = $total over disk cap $DISK_CAP_BYTES; nothing written"
		exit 1
	fi
	free_bytes="$(df -Pk "$BACKUP_DIR" | awk 'NR==2 {print $4 * 1024}')"
	case "$free_bytes" in ''|*[!0-9]*) echo "backup: cannot read free disk; refusing"; exit 1 ;; esac
	if [ "$free_bytes" -lt $((estimate + MIN_FREE_BYTES)) ]; then
		echo "backup: refusing $vol: free disk $free_bytes below estimate $estimate plus floor $MIN_FREE_BYTES; nothing written"
		exit 1
	fi
	out="$BACKUP_DIR/${vol}-${stamp}.tar.gz"
	docker run --rm -v "$full:/data:ro" -v "$(cd "$BACKUP_DIR" && pwd):/backup" \
		alpine:3.20 tar czf "/backup/$(basename "$out")" -C /data .
	sha256sum "$out" > "$out.sha256"
	# Defense in depth: the real archive must also fit the cap.
	real=$((vol_bytes + kept + $(file_bytes "$out") + $(file_bytes "$out.sha256")))
	if [ "$real" -gt "$DISK_CAP_BYTES" ]; then
		rm -f "$out" "$out.sha256"
		echo "backup: refusing $vol: written archive pushed total $real over disk cap $DISK_CAP_BYTES; archive removed"
		exit 1
	fi
	echo "backup: $out"
	made=$((made + 1))
	# Prune to the bounded keep count.
	ls -1t "$BACKUP_DIR/${vol}-"*.tar.gz 2>/dev/null | tail -n +"$((BACKUP_KEEP + 1))" | while read -r old; do
		rm -f "$old" "$old.sha256"
	done
done
echo "backup: $made volume archive(s) in $BACKUP_DIR"
