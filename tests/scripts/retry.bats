#!/usr/bin/env bats

RETRY="$(cd "$(dirname "${BATS_TEST_FILENAME}")/../.." && pwd -P)/.github/scripts/retry.sh"

setup() {
    export RETRY_WAITS="0 0"
    export CALLS="$BATS_TEST_TMPDIR/calls"
    export ARGV="$BATS_TEST_TMPDIR/argv"
    cat >"$BATS_TEST_TMPDIR/flaky" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$ARGV"
echo >>"$CALLS"
[[ $(wc -l <"$CALLS") -gt $FAILURES ]] || exit 7
STUB
    chmod +x "$BATS_TEST_TMPDIR/flaky"
}

@test "a command that succeeds runs once" {
    FAILURES=0 run "$RETRY" "$BATS_TEST_TMPDIR/flaky" "two words" three
    [ "$status" -eq 0 ]
    [ "$(cat "$ARGV")" = $'two words\nthree' ]
    [ "$(wc -l <"$CALLS")" -eq 1 ]
}

@test "a command that fails runs again until it succeeds" {
    FAILURES=2 run "$RETRY" "$BATS_TEST_TMPDIR/flaky"
    [ "$status" -eq 0 ]
    [ "$(wc -l <"$CALLS")" -eq 3 ]
}

@test "a command that never succeeds ends with its own status" {
    FAILURES=9 run "$RETRY" "$BATS_TEST_TMPDIR/flaky"
    [ "$status" -eq 7 ]
    [ "$(wc -l <"$CALLS")" -eq 3 ]
}

@test "no command is a usage error" {
    run "$RETRY"
    [ "$status" -eq 2 ]
}
