#!/bin/sh
set -eu

BACKUP_DIR="${BACKUP_DIR:-/backups}"
SEAWEEDFS_DIR="${SEAWEEDFS_DIR:-/seaweedfs-data}"
BACKUP_RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-7}"
BACKUP_MIN_KEEP="${BACKUP_MIN_KEEP:-2}"
BACKUP_MIN_FREE_MB="${BACKUP_MIN_FREE_MB:-6144}"
BACKUP_CRON="${BACKUP_CRON:-0 3 * * *}"

run_once() {
	mkdir -p "$BACKUP_DIR"

	avail_mb="$(df -Pm "$BACKUP_DIR" | awk 'NR==2 {print $4}')"
	if [ "$avail_mb" -lt "$BACKUP_MIN_FREE_MB" ]; then
		echo "backup skipped: only ${avail_mb}MiB free in $BACKUP_DIR (need >= ${BACKUP_MIN_FREE_MB}MiB)" >&2
		exit 1
	fi

	ts="$(date -u +%Y-%m-%dT%H%M%SZ)"
	tmp="$BACKUP_DIR/.tmp-$ts"
	dest="$BACKUP_DIR/$ts"
	trap 'rm -rf "$tmp"' EXIT INT TERM
	mkdir -p "$tmp"

	echo "starting backup $ts"
	pg_dump --format=custom --compress=6 --file="$tmp/postgres.dump"
	tar -czf "$tmp/seaweedfs.tar.gz" -C "$SEAWEEDFS_DIR" .
	(cd "$tmp" && sha256sum postgres.dump seaweedfs.tar.gz > SHA256SUMS)

	mv "$tmp" "$dest"
	trap - EXIT INT TERM
	pg_size="$(du -h "$dest/postgres.dump" | cut -f1)"
	s3_size="$(du -h "$dest/seaweedfs.tar.gz" | cut -f1)"
	echo "backup completed: $dest (postgres: $pg_size, seaweedfs: $s3_size)"

	prune_old
}

prune_old() {
	kept=0
	# Keep at least BACKUP_MIN_KEEP newest backups regardless of age.
	for dir in $(find "$BACKUP_DIR" -mindepth 1 -maxdepth 1 -type d -name '20*Z' | sort -r); do
		kept=$((kept + 1))
		if [ "$kept" -le "$BACKUP_MIN_KEEP" ]; then
			continue
		fi
		if [ -n "$(find "$dir" -maxdepth 0 -mtime +"$BACKUP_RETENTION_DAYS")" ]; then
			echo "pruning old backup: $dir"
			rm -rf "$dir"
		fi
	done
}

case "${1:-}" in
	--once)
		run_once
		;;
	"")
		printf '%s /usr/local/bin/backup.sh --once\n' "$BACKUP_CRON" > /etc/crontabs/root
		echo "backup scheduler started (cron: $BACKUP_CRON, retention: ${BACKUP_RETENTION_DAYS}d, min keep: $BACKUP_MIN_KEEP)"
		exec crond -f -l 8
		;;
	*)
		echo "usage: $0 [--once]" >&2
		exit 2
		;;
esac
