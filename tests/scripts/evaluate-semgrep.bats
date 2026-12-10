#!/usr/bin/env bats

EVALUATE="$(cd "$(dirname "${BATS_TEST_FILENAME}")/../.." && pwd -P)/.github/scripts/evaluate-semgrep.py"

FINDING='{"ruleId":"use-of-md5","locations":[{"physicalLocation":{"artifactLocation":{"uri":"main.go"},"region":{"startLine":8}}}]}'
SUPPRESSED='{"ruleId":"use-of-md5","suppressions":[{"kind":"inSource"}],"locations":[{"physicalLocation":{"artifactLocation":{"uri":"main.go"},"region":{"startLine":8}}}]}'

setup() {
    cd "$BATS_TEST_TMPDIR"
}

sarif_with() {
    printf '{"runs":[{"invocations":[{"executionSuccessful":true}],"results":[%s]}]}' "$1" >semgrep.sarif
}

report_with() {
    printf '{"paths":{"scanned":[%s]},"errors":[%s]}' "$1" "${2:-}" >semgrep.json
}

gate() {
    local event="$1" outcome="${2:-success}" pr=false
    [ "$event" = pr ] && pr=true
    run env ENFORCE="$pr" DIFF_SCAN="$pr" SCAN_OUTCOME="$outcome" python3 "$EVALUATE"
}

@test "a blocking finding fails a pull request" {
    sarif_with "$FINDING"
    report_with '"main.go"'
    gate pr
    [ "$status" -eq 1 ]
    [[ "$output" == *"main.go:8  use-of-md5"* ]]
    [[ "$output" == *"Semgrep scanned 1 files, 0 with errors, 0 not analysed: 1 blocking, 0 suppressed"* ]]
}

@test "a blocking finding is report-only on a full-tree scan" {
    sarif_with "$FINDING"
    report_with '"main.go"'
    gate tree
    [ "$status" -eq 0 ]
    [[ "$output" == *"Report-only for this event"* ]]
}

@test "a clean scan passes" {
    sarif_with ''
    report_with '"main.go","Dockerfile"'
    gate pr
    [ "$status" -eq 0 ]
    gate tree
    [ "$status" -eq 0 ]
    [[ "$output" == *"Semgrep scanned 2 files, 0 with errors, 0 not analysed: 0 blocking, 0 suppressed"* ]]
}

@test "a suppressed finding passes and is counted" {
    sarif_with "$SUPPRESSED"
    report_with '"main.go"'
    gate pr
    [ "$status" -eq 0 ]
    [[ "$output" == *"0 blocking, 1 suppressed via nosemgrep"* ]]
}

@test "a pull request diff with no scanned files passes and says so" {
    sarif_with ''
    report_with ''
    gate pr
    [ "$status" -eq 0 ]
    [[ "$output" == *"Semgrep scanned 0 files for this diff"* ]]
}

@test "a full-tree scan with no scanned files fails" {
    sarif_with ''
    report_with ''
    gate tree
    [ "$status" -eq 1 ]
    [[ "$output" == *"::error title=Semgrep::Semgrep scanned 0 files for the whole tree"* ]]
}

@test "a failed scan step fails before the reports are read" {
    sarif_with ''
    report_with ''
    gate pr failure
    [ "$status" -eq 1 ]
    [[ "$output" == *"the Semgrep scan step ended with failure"* ]]
    [[ "$output" != *"for this diff"* ]]
}

@test "a missing SARIF report fails" {
    report_with '"main.go"'
    gate pr
    [ "$status" -eq 1 ]
    [[ "$output" == *"cannot read semgrep.sarif"* ]]
}

@test "a missing JSON report fails" {
    sarif_with ''
    gate tree
    [ "$status" -eq 1 ]
    [[ "$output" == *"cannot read semgrep.json"* ]]
}

@test "a SARIF report without runs fails" {
    report_with '"main.go"'
    for body in '{}' '{"runs":[]}' '{"runs":null}'; do
        printf '%s' "$body" >semgrep.sarif
        gate pr
        [ "$status" -eq 1 ]
        [[ "$output" == *"the SARIF report has no runs"* ]]
    done
}

@test "a run that did not execute successfully fails" {
    report_with '"main.go"'
    for run in '{"invocations":[{"executionSuccessful":false}],"results":[]}' '{"invocations":[],"results":[]}' '{"results":[]}'; do
        printf '{"runs":[%s]}' "$run" >semgrep.sarif
        gate pr
        [ "$status" -eq 1 ]
        [[ "$output" == *"1 of 1 runs did not execute successfully"* ]]
    done
}

@test "a JSON report without a scanned list fails" {
    sarif_with ''
    for body in '{}' '{"paths":null}' '{"paths":{"scanned":null}}'; do
        printf '%s' "$body" >semgrep.json
        gate pr
        [ "$status" -eq 1 ]
        [[ "$output" == *"the JSON report does not list the scanned files"* ]]
    done
}

@test "partial parsing counts as an error, not as a file not analysed" {
    sarif_with ''
    report_with '"Dockerfile"' '{"type":["PartialParsing",[]],"path":"Dockerfile"}'
    gate tree
    [ "$status" -eq 0 ]
    [[ "$output" == *"Semgrep scanned 1 files, 1 with errors, 0 not analysed"* ]]
}

@test "one file not analysed out of two passes" {
    sarif_with ''
    report_with '"main.go","Dockerfile"' '{"type":"Other syntax error","path":"Dockerfile"}'
    gate tree
    [ "$status" -eq 0 ]
    [[ "$output" == *"Semgrep scanned 2 files, 1 with errors, 1 not analysed"* ]]
}

@test "a full-tree scan that could not analyse any file fails" {
    sarif_with ''
    report_with '"Dockerfile"' '{"type":"Other syntax error","path":"Dockerfile"}'
    gate tree
    [ "$status" -eq 1 ]
    [[ "$output" == *"::error title=Semgrep::Semgrep could not analyse any file of the whole tree"* ]]
}

@test "a pull request that could not analyse any file passes with a warning" {
    sarif_with ''
    report_with '"Dockerfile"' '{"type":"Other syntax error","path":"Dockerfile"}'
    gate pr
    [ "$status" -eq 0 ]
    [[ "$output" == *"::warning title=Semgrep::Semgrep could not analyse any file of this diff"* ]]
}

@test "an error without a scanned path is not counted against a file" {
    sarif_with ''
    report_with '"main.go"' '{"type":"Rule parse error"}'
    gate tree
    [ "$status" -eq 0 ]
    [[ "$output" == *"Semgrep scanned 1 files, 0 with errors, 0 not analysed"* ]]
}
