#!/usr/bin/env bats

GUARD="$(cd "$(dirname "${BATS_TEST_FILENAME}")/../.." && pwd -P)/.github/scripts/ensure-checker-sees-every-commit.sh"

setup() {
    mkdir -p "$BATS_TEST_TMPDIR/bin"
    cat > "$BATS_TEST_TMPDIR/bin/gh" <<'GH'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$GH_CALLS"
[ -z "${GH_FAIL:-}" ] || { echo "HTTP 404" >&2; exit 1; }
while [ $# -gt 0 ]; do case "$1" in --jq) expr=$2; shift 2 ;; *) shift ;; esac; done
jq -r "$expr" "$GH_RESPONSE"
GH
    chmod +x "$BATS_TEST_TMPDIR/bin/gh"
    export PATH="$BATS_TEST_TMPDIR/bin:$PATH"
    export GH_CALLS="$BATS_TEST_TMPDIR/gh-calls"
    export GH_RESPONSE="$BATS_TEST_TMPDIR/response.json"
    export GITHUB_EVENT_PATH="$BATS_TEST_TMPDIR/event.json"
    export REPO=owner/repo PR_NUMBER=7 BEFORE=b4 AFTER=af
    echo '{}' > "$GITHUB_EVENT_PATH"
}

commits() {
    jq -cn --args '[$ARGS.positional[] | {commit: {message: .}}]' "$@"
}

many_commits() {
    jq -cn --argjson n "$1" '[range($n) | {commit: {message: "ci: commit \(.) here"}}]'
}

pull_request_with() {
    export EVENT_NAME=pull_request
    printf '%s\n' "$1" > "$GH_RESPONSE"
}

push_with() {
    export EVENT_NAME=push
    jq -cn --argjson c "$1" '{commits: $c}' > "$GH_RESPONSE"
    jq -cn --argjson n "$2" '{commits: [range($n) | {id: "\(.)"}]}' > "$GITHUB_EVENT_PATH"
}

guard() {
    run bash "$GUARD"
}

assert_passes_with() {
    [ "$status" -eq 0 ] || { echo "expected the guard to pass, got $status:" >&2; echo "$output" >&2; return 1; }
    [[ "$output" == *"$1"* ]] || { echo "expected '$1' in:" >&2; echo "$output" >&2; return 1; }
}

assert_fails_with() {
    [ "$status" -eq 1 ] || { echo "expected exit 1, got $status:" >&2; echo "$output" >&2; return 1; }
    [[ "$output" == *"$1"* ]] || { echo "expected '$1' in:" >&2; echo "${output:-<nothing>}" >&2; return 1; }
}

@test "a pull request with commits passes and reports the count" {
    pull_request_with "$(commits 'ci: a b cd' 'ci: d e f' 'ci: g h i')"
    guard
    assert_passes_with "3 commits to check"
    grep -qxF -- 'api --paginate repos/owner/repo/pulls/7/commits --jq .[].commit.message | length' "$GH_CALLS"
}

@test "a pull request with zero commits fails" {
    pull_request_with "$(commits)"
    guard
    assert_fails_with "Zero commits to check"
}

@test "a pull request with an empty commit message fails" {
    pull_request_with "$(commits 'ci: a b c' '')"
    guard
    assert_fails_with "1 of 2 commits have an empty message"
}

@test "a pull request with 100 commits passes" {
    pull_request_with "$(many_commits 100)"
    guard
    assert_passes_with "100 commits to check"
}

@test "a pull request with 101 commits fails because the checker reads only 100" {
    pull_request_with "$(many_commits 101)"
    guard
    assert_fails_with "reads only the last 100"
}

@test "a push with more than 100 commits passes because the limit applies to pull requests" {
    push_with "$(many_commits 101)" 101
    guard
    assert_passes_with "101 commits to check"
}

@test "a push whose payload lists every commit passes and reports the count" {
    push_with "$(commits 'ci: a b cd' 'ci: d e f')" 2
    guard
    assert_passes_with "2 commits to check"
    grep -qxF -- 'api --paginate repos/owner/repo/compare/b4...af --jq .commits[].commit.message | length' "$GH_CALLS"
}

@test "a push with an empty range fails" {
    push_with "$(commits)" 0
    guard
    assert_fails_with "Zero commits to check"
}

@test "a push with an empty commit message fails" {
    push_with "$(commits '' 'ci: d e f')" 2
    guard
    assert_fails_with "1 of 2 commits have an empty message"
}

@test "a push whose payload lists fewer commits than the range fails" {
    push_with "$(commits 'ci: a b c' 'ci: d e f' 'ci: g h i')" 2
    guard
    assert_fails_with "payload lists 2 of 3 commits"
}

@test "a failed API call fails the guard" {
    pull_request_with "$(commits 'ci: a b c')"
    export GH_FAIL=1
    guard
    assert_fails_with "HTTP 404"
}

@test "an event without commits fails" {
    export EVENT_NAME=workflow_dispatch
    guard
    assert_fails_with "Event workflow_dispatch carries no commits to check"
}
