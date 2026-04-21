#!/bin/sh
# Periodic logical backup runner. Designed to be invoked from cron / a long-
# running container loop. Keeps 14 daily snapshots; older ones are pruned.
set -eu

OUT_DIR="${OUT_DIR:-/backups}"
RETAIN_DAYS="${RETAIN_DAYS:-14}"

mkdir -p "$OUT_DIR"

stamp=$(date +%F-%H%M)
out="$OUT_DIR/explorer-$stamp.dump"

echo "[$(date -u)] dumping to $out"
pg_dump --format=c --compress=6 --no-owner --no-acl --file="$out"

# Quick smoke-test: pg_restore --list should succeed on a healthy archive.
pg_restore --list "$out" >/dev/null

echo "[$(date -u)] dump ok ($(wc -c <"$out") bytes)"

find "$OUT_DIR" -name 'explorer-*.dump' -mtime +"$RETAIN_DAYS" -print -delete || true
