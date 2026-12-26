#!/bin/sh
# Saves a copy of the database in Docker. Usage: backup.sh <folder>
# Copy the files off the VM too: a backup beside the database is lost with it.
set -eu
umask 077
out="$1/mates-$(date -u +%Y%m%dT%H%M%SZ).dump"
cd "$(dirname "$0")"
trap 'rm -f "$out.part"' EXIT
docker compose exec -T db pg_dump -U mates -Fc mates > "$out.part"
mv "$out.part" "$out"
echo "$out"
