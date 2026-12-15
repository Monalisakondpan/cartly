#!/usr/bin/env bash
# Restores a backup made by scripts/backup.sh into the running Docker Compose
# deployment, replacing its current data.
#
#   bash scripts/restore.sh backups/cartly-2026-12-15T1030.dump
#   bash scripts/restore.sh backups/cartly-2026-12-15T1030.dump backups/uploads-2026-12-15T1030.tar.gz
set -euo pipefail
# Git Bash on Windows would rewrite /container/paths; keep them as written.
export MSYS_NO_PATHCONV=1
cd "$(dirname "$0")/.."
dump="${1:?usage: restore.sh <cartly-*.dump> [uploads-*.tar.gz]}"
images="${2:-}"
project="${COMPOSE_PROJECT_NAME:-cartly}"

read -r -p "This replaces all data in '$project' with $dump. Type yes to continue: " answer
[ "$answer" = "yes" ] || { echo "Cancelled."; exit 1; }

# --clean --if-exists drops each object before recreating it; one transaction,
# so a failed restore leaves the database as it was.
docker compose -p "$project" exec -T db pg_restore -U cartly -d cartly --clean --if-exists --no-owner --single-transaction < "$dump"
echo "database restored from $dump"

if [ -n "$images" ]; then
  docker run --rm -i -v "${project}_uploads:/uploads" alpine:3 tar -C /uploads -xzf - < "$images"
  echo "images restored from $images"
fi
echo "Restart the API so nothing cached survives: docker compose -p $project restart api"
