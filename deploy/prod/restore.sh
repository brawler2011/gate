#!/bin/sh
set -eu

if [ "${1:-}" = "" ] || [ "${2:-}" != "--yes" ]; then
	echo "usage: $0 <backup-dir> --yes" >&2
	echo "warning: this replaces all PostgreSQL and SeaweedFS data in the running Compose stack." >&2
	exit 2
fi

BACKUP_PATH="$1"
if [ ! -f "$BACKUP_PATH/postgres.dump" ] || [ ! -f "$BACKUP_PATH/seaweedfs.tar.gz" ] || [ ! -f "$BACKUP_PATH/SHA256SUMS" ]; then
	echo "invalid backup directory: $BACKUP_PATH" >&2
	exit 1
fi

echo "verifying checksums in $BACKUP_PATH"
(cd "$BACKUP_PATH" && sha256sum -c SHA256SUMS)

echo "stopping application services"
docker compose stop backend go-judge typeset encoder integrity seaweedfs backup

echo "restoring PostgreSQL"
docker compose up -d postgres --wait
docker compose exec -T postgres psql -U postgres -d postgres -v ON_ERROR_STOP=1 <<'SQL'
SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'gate' AND pid <> pg_backend_pid();
DROP DATABASE IF EXISTS gate;
CREATE DATABASE gate;
SQL
docker compose exec -T postgres pg_restore -U postgres -d gate --no-owner --no-privileges < "$BACKUP_PATH/postgres.dump"

echo "restoring SeaweedFS volume"
seaweed_vol="$(docker compose config --volumes | awk '$0 == "seaweedfs-data" {print; exit}')"
project="$(basename "$PWD")"
docker run --rm \
	-v "${project}_${seaweed_vol}:/seaweedfs-data" \
	-v "$BACKUP_PATH:/backup:ro" \
	alpine:3.21 \
	sh -eu -c 'rm -rf /seaweedfs-data/* /seaweedfs-data/.[!.]* /seaweedfs-data/..?* && tar -xzf /backup/seaweedfs.tar.gz -C /seaweedfs-data'

echo "starting full stack"
docker compose up -d
echo "restore complete from $BACKUP_PATH"
