#!/bin/sh
set -eu

site=$(cd "$(dirname "$0")/.." && pwd)
edits="$site/.text-edits.json"
heartbeat="$site/.text-edits.listening"
seen="$site/.text-edits.seen"
interval="${TEXT_EDITS_INTERVAL:-3}"

trap 'rm -f "$heartbeat"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

[ -f "$seen" ] || touch "$seen"

while :; do
  touch "$heartbeat"
  if [ -f "$edits" ] && [ -n "$(find "$edits" -newer "$seen")" ]; then
    touch "$seen"
    echo "text edits changed at $(date -u +%FT%TZ): $edits"
    exit 0
  fi
  sleep "$interval"
done
