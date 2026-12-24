#!/usr/bin/env bash

set -uo pipefail

if [[ $# -eq 0 ]]; then
  echo "Usage: retry.sh <command> [argument...]" >&2
  exit 2
fi

for wait in ${RETRY_WAITS-15 30 60}; do
  "$@" && exit 0
  echo "::warning::'$*' failed, retrying in ${wait}s"
  sleep "$wait"
done

exec "$@"
