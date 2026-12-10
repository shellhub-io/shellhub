#!/usr/bin/env bats

RUN_GO_TESTS="$(cd "$(dirname "${BATS_TEST_FILENAME}")/../.." && pwd -P)/.github/scripts/run-go-tests.sh"

setup() {
    mkdir -p "$BATS_TEST_TMPDIR/bin"
    cat >"$BATS_TEST_TMPDIR/bin/gotestsum" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$ARGV"
[[ -f $EVENTS ]] || exit 2
while [[ $# -gt 0 && $1 != --jsonfile ]]; do shift; done
cat "$EVENTS" >"$2"
exit "${GOTESTSUM_STATUS:-0}"
STUB
    chmod +x "$BATS_TEST_TMPDIR/bin/gotestsum"
    PATH="$BATS_TEST_TMPDIR/bin:$PATH"
    export EVENTS="$BATS_TEST_TMPDIR/events.json"
    export ARGV="$BATS_TEST_TMPDIR/argv"
    JSONFILE="$BATS_TEST_TMPDIR/tests.json"
}

event() {
    printf '{"Time":"2026-12-10T00:00:00Z","Action":"%s","Package":"p","Test":"%s"}\n' "$1" "$2"
}

@test "counts passed, failed and skipped tests" {
    {
        event run TestA
        event output TestA
        event pass TestA
        event pass TestA/sub
        event fail TestB
        event skip TestC
        printf '{"Action":"pass","Package":"p"}\n'
    } >"$EVENTS"
    GOTESTSUM_STATUS=1 run bash "$RUN_GO_TESTS" "$JSONFILE" ./...
    [ "$status" -eq 1 ]
    [[ "$output" == *"2 tests passed, 1 failed, 1 skipped"* ]]
}

@test "passes when tests ran and gotestsum passed" {
    event pass TestA >"$EVENTS"
    run bash "$RUN_GO_TESTS" "$JSONFILE" ./...
    [ "$status" -eq 0 ]
    [[ "$output" == *"1 tests passed, 0 failed, 0 skipped"* ]]
}

@test "passes the go test arguments through to gotestsum in order" {
    event pass TestA >"$EVENTS"
    run bash "$RUN_GO_TESTS" "$JSONFILE" -tags docker -race -run '^TestA$' ./...
    [ "$status" -eq 0 ]
    [ "$(sed -n '/^--$/,$p' "$ARGV")" = "$(printf '%s\n' -- -tags docker -race -run '^TestA$' ./...)" ]
    grep -qxF -- "$JSONFILE" "$ARGV"
}

@test "prints the counts and returns the gotestsum status" {
    event pass TestA >"$EVENTS"
    GOTESTSUM_STATUS=7 run bash -e "$RUN_GO_TESTS" "$JSONFILE" ./...
    [ "$status" -eq 7 ]
    [[ "$output" == *"1 tests passed, 0 failed, 0 skipped"* ]]
}

@test "fails when no test ran" {
    printf '{"Action":"output","Package":"p","Output":"testing: warning: no tests to run\\n"}\n{"Action":"pass","Package":"p"}\n' >"$EVENTS"
    run bash "$RUN_GO_TESTS" "$JSONFILE" ./...
    [ "$status" -eq 1 ]
    [[ "$output" == *"0 tests passed, 0 failed, 0 skipped"* ]]
    [[ "$output" == *"no test ran"* ]]
}

@test "fails when every test was skipped" {
    event skip TestA >"$EVENTS"
    run bash "$RUN_GO_TESTS" "$JSONFILE" ./...
    [ "$status" -eq 1 ]
    [[ "$output" == *"no test ran"* ]]
}

@test "fails when gotestsum wrote no jsonfile" {
    run bash "$RUN_GO_TESTS" "$JSONFILE" ./...
    [ "$status" -eq 1 ]
    [ ! -e "$JSONFILE" ]
}

@test "refuses to run without go test arguments" {
    run bash "$RUN_GO_TESTS" "$JSONFILE"
    [ "$status" -eq 2 ]
}
