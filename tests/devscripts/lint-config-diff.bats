#!/usr/bin/env bats

REPO="$(cd "$(dirname "${BATS_TEST_FILENAME}")/../.." && pwd -P)"

setup() {
    mkdir -p "$BATS_TEST_TMPDIR/shellhub/devscripts"
    cp "$REPO/devscripts/lint-config-diff" "$BATS_TEST_TMPDIR/shellhub/devscripts/"
    DIFF="$BATS_TEST_TMPDIR/shellhub/devscripts/lint-config-diff"
    OTHER="$BATS_TEST_TMPDIR/other.yaml"
    EXPECTED="$BATS_TEST_TMPDIR/expected"

    config > "$BATS_TEST_TMPDIR/shellhub/.golangci.yaml"
    config > "$OTHER"
}

config() {
    cat <<'YAML'
version: "2"
formatters:
  enable:
    - gofumpt
linters:
  exclusions:
    rules:
      - path: _test\.go$
        linters:
          - unparam
  enable:
    - revive
    - gosec
  settings:
    forbidigo:
      forbid:
        - pattern: ^time\.Now$
          msg: take the clock as a dependency
            so a test can control it
    depguard:
      rules:
        all:
          deny:
            - pkg: crypto/md5
              desc: 'MD5 is broken'
    staticcheck:
      checks: ["all", "-SA1029"]
    revive:
      rules:
        - name: exported
          arguments:
            - strict
        - name: var-naming
    gosec:
      config:
        G306: "0600"
YAML
}

replace() {
    cp "$OTHER" "$OTHER.before"
    sed -i "s|$1|$2|" "$OTHER"
    ! cmp -s "$OTHER.before" "$OTHER"
}

assert_same() {
    run "$DIFF" "$OTHER"
    [ "$status" -eq 0 ] || { echo "$output" >&2; return 1; }
}

assert_differs() {
    local entry
    run "$DIFF" "$OTHER"
    [ "$status" -eq 1 ] || { echo "$output" >&2; return 1; }
    for entry in "$@"; do
        grep -qxF -- "$entry" <<<"$output" || { echo "no '$entry' in: $output" >&2; return 1; }
    done
}

assert_unreadable() {
    [ "$status" -eq 2 ] || { echo "$output" >&2; return 1; }
    [[ "$output" == *"$1"* ]] || { echo "no '$1' in: $output" >&2; return 1; }
}

@test "equal configs pass and the entries are counted" {
    assert_same
    [[ "$output" == *"10 entries compared, 0 expected differences"* ]]
}

@test "shellhub's own config can be read" {
    run "$REPO/devscripts/lint-config-diff" "$REPO/.golangci.yaml"
    [ "$status" -eq 0 ]
}

@test "a linter that only one config enables is reported" {
    replace '^    - gosec$' '    - noctx'
    assert_differs '-enable=gosec' '+enable=noctx'
}

@test "a formatter that only one config enables is reported" {
    replace '    - gofumpt' '    - gci'
    assert_differs '-formatters.enable=gofumpt' '+formatters.enable=gci'
}

@test "a different default set and a disabled linter are reported" {
    replace '^  enable:$' '  default: all\n  disable:\n    - noctx\n  enable:'
    assert_differs '+default=all' '+disable=noctx'
}

@test "a different setting is reported" {
    replace 'crypto/md5' 'crypto/sha1'
    replace '"-SA1029"' '"-SA1000"'
    replace 'G306: "0600"' 'G306: "0644"'
    assert_differs \
        '-settings.depguard.rules.all.deny.pkg=crypto/md5' \
        '+settings.depguard.rules.all.deny.pkg=crypto/sha1' \
        '-settings.staticcheck.checks=["all","-SA1029"]' \
        '+settings.staticcheck.checks=["all","-SA1000"]' \
        '-settings.gosec.config.G306=0600' \
        '+settings.gosec.config.G306=0644'
}

@test "a field that moves to another item of a list is reported" {
    replace '^        - name: exported$' '        - name: swap'
    replace '^        - name: var-naming$' '        - name: exported'
    replace '^        - name: swap$' '        - name: var-naming'
    assert_differs \
        '-settings.revive.rules[exported].arguments=["strict"]' \
        '+settings.revive.rules[var-naming].arguments=["strict"]'
}

@test "messages are ignored" {
    replace 'take the clock as a dependency' 'read the time from the clock'
    replace "'MD5 is broken'" "'use sha256'"
    assert_same
}

@test "exclusions are ignored, a folded one too" {
    replace '          - unparam' '          - noctx\n        text: >-\n          some long\n          regex'
    assert_same
}

@test "the order of the linters is ignored" {
    replace '^    - gosec$' ''
    replace '^    - revive$' '    - gosec\n    - revive'
    assert_same
}

@test "the order of the keys of an item is ignored" {
    replace '^        - name: exported$' '        - arguments: [strict]\n          name: exported'
    replace '^          arguments:$' ''
    replace '^            - strict$' ''
    assert_same
}

@test "the way a value is written is ignored" {
    replace 'pattern: ^time\\.Now\$' 'pattern: "^time\\\\.Now$" # the clock'
    replace 'pkg: crypto/md5' "pkg: 'crypto/md5'"
    replace 'checks: \["all", "-SA1029"\]' 'checks:\n        - all\n        - "-SA1029"'
    assert_same
}

@test "an expected difference passes and is counted" {
    replace '^    - gosec$' ''
    echo '-enable=gosec' > "$EXPECTED"
    run "$DIFF" "$OTHER" "$EXPECTED"
    [ "$status" -eq 0 ]
    [[ "$output" == *"1 expected differences"* ]]
}

@test "an expected difference does not hide another one" {
    replace '^    - gosec$' '    - noctx'
    echo '-enable=gosec' > "$EXPECTED"
    run "$DIFF" "$OTHER" "$EXPECTED"
    [ "$status" -eq 1 ]
    [[ "$output" == *"+enable=noctx"* ]]
    [[ "$output" != *"-enable=gosec"* ]]
}

@test "an expected difference that is gone fails" {
    echo '-enable=gosec' > "$EXPECTED"
    run "$DIFF" "$OTHER" "$EXPECTED"
    [ "$status" -eq 1 ]
    [[ "$output" == *"-enable=gosec"*"are gone"* ]]
}

@test "a config that only sets a default is read" {
    printf '%s\n' 'linters:' '  default: all' > "$OTHER"
    assert_differs '+default=all' '-enable=gosec'
}

@test "a config that enables no linter fails with 2" {
    printf '%s\n' 'linters:' '  settings:' '    govet:' '      enable: [nilness]' > "$OTHER"
    run "$DIFF" "$OTHER"
    assert_unreadable 'enables no linter'
}

@test "a file that is not YAML fails with 2" {
    printf '%s\n' 'linters:' '  enable: [revive' > "$OTHER"
    run "$DIFF" "$OTHER"
    assert_unreadable "cannot parse $OTHER"
}

@test "a file that is missing fails with 2" {
    run "$DIFF" "$BATS_TEST_TMPDIR/missing.yaml"
    assert_unreadable 'cannot read'
    run "$DIFF" "$OTHER" "$BATS_TEST_TMPDIR/missing"
    assert_unreadable 'missing'
}

@test "the order of a list that a linter reads in order is reported" {
    replace '\["all", "-SA1029"\]' '["-SA1029", "all"]'
    assert_differs \
        '-settings.staticcheck.checks=["all","-SA1029"]' \
        '+settings.staticcheck.checks=["-SA1029","all"]'
}

@test "the order of the keys of an item without a name is ignored" {
    local first='      - github.com/x/y: {reason: r, version: v}' second='      - github.com/x/y: {version: v, reason: r}'
    printf '%s\n' '    gomodguard:' '      blocked:' "  $first" >> "$BATS_TEST_TMPDIR/shellhub/.golangci.yaml"
    printf '%s\n' '    gomodguard:' '      blocked:' "  $second" >> "$OTHER"
    assert_same
}

@test "a depguard rule that names this repository's directories is ignored" {
    replace '^        all:$' '        layout:\n          files:\n            - "${config-path}/pkg/**"\n          deny:\n            - pkg: example.com/server\n        all:'
    assert_same
}

@test "a depguard rule for every repository is compared" {
    replace '^        all:$' '        shared:\n          files:\n            - "$all"\n          deny:\n            - pkg: example.com/old\n        all:'
    assert_differs '+settings.depguard.rules.shared.files=["$all"]' '+settings.depguard.rules.shared.deny.pkg=example.com/old'
}
