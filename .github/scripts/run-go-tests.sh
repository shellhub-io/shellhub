#!/usr/bin/env bash

set -uo pipefail

if [[ $# -lt 2 ]]; then
  echo "Usage: run-go-tests.sh <jsonfile> <go test arguments>..." >&2
  exit 2
fi

jsonfile=$1
shift

status=0
gotestsum --format pkgname-and-test-fails --jsonfile "$jsonfile" -- "$@" || status=$?

awk '
  /"Test":"/ {
    if (/"Action":"pass"/) passed++
    else if (/"Action":"fail"/) failed++
    else if (/"Action":"skip"/) skipped++
  }
  END {
    printf "%d tests passed, %d failed, %d skipped\n", passed, failed, skipped
    if (passed + failed == 0) {
      print "run-go-tests.sh: no test ran" > "/dev/stderr"
      exit 1
    }
  }
' "$jsonfile" || exit 1

exit "$status"
