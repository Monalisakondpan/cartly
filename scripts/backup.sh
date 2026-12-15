#!/usr/bin/env bash
# Backs up the Docker Compose deployment: the whole database (with
# UPLOAD_STORAGE=postgres that includes every image) and, with disk storage,
# the uploaded images. Files go to ./backups (or the folder given as $1),
# named by date and time.
#
#   bash scripts/backup.sh                # ./backups/cartly-2026-12-15T1030.dump
#   bash scripts/backup.sh /mnt/nas       # somewhere else
#   KEEP=14 bash scripts/backup.sh        # keep the newest 14 (default 7)
#
# Copy the backups off this machine too (another disk, a NAS or cloud
# storage): a backup on the same disk is lost with it. Run it from cron or a
# scheduled task, e.g. daily: 0 3 * * * cd /srv/cartly && bash scripts/backup.sh
set -euo pipefail
# Git Bash on Windows would rewrite /container/paths; keep them as written.
export MSYS_NO_PATHCONV=1
cd "$(dirname "$0")/.."
out="${1:-backups}"
keep="${KEEP:-7}"
project="${COMPOSE_PROJECT_NAME:-cartly}"
stamp="$(date +%Y-%m-%dT%H%M)"
mkdir -p "$out"

# -Fc: compressed custom format, restorable with pg_restore (also table by table).
docker compose -p "$project" exec -T db pg_dump -U cartly -d cartly -Fc > "$out/cartly-$stamp.dump.part"
mv "$out/cartly-$stamp.dump.part" "$out/cartly-$stamp.dump"
echo "database -> $out/cartly-$stamp.dump ($(du -h "$out/cartly-$stamp.dump" | cut -f1))"

# Images on disk (UPLOAD_STORAGE=disk) live in the uploads volume. The API
# image has no shell tools, so a throwaway Alpine container reads the volume.
volume="${project}_uploads"
if docker volume inspect "$volume" >/dev/null 2>&1; then
  docker run --rm -v "$volume:/uploads:ro" alpine:3 tar -C /uploads -czf - . > "$out/uploads-$stamp.tar.gz"
  echo "images   -> $out/uploads-$stamp.tar.gz"
fi

# Keep only the newest $keep of each kind.
for kind in cartly uploads; do
  ls -1t "$out"/$kind-*.* 2>/dev/null | tail -n +"$((keep + 1))" | while read -r old; do rm -f -- "$old"; done
done
