#!/bin/sh
# Daily backup script for Synology NAS Task Scheduler.
# Keeps compressed snapshots of durable audit & operational data for 30 days.
set -eu

DATA_DIR="${DATA_DIR:-/volume1/docker/datamars/data}"
BACKUP_DIR="${BACKUP_DIR:-/volume1/docker/datamars/backups}"
STAMP="$(date +%Y-%m-%d_%H%M%S)"
ARCHIVE="${BACKUP_DIR}/datamars-data-${STAMP}.tar.gz"

mkdir -p "${BACKUP_DIR}"
tar -czf "${ARCHIVE}" -C "${DATA_DIR}" .
find "${BACKUP_DIR}" -name "datamars-data-*.tar.gz" -type f -mtime +30 -delete

echo "Backup completed: ${ARCHIVE}"
