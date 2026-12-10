#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd -P)"
name_args=()
[ -n "${E2E_STACK_NAME:-}" ] && name_args=(--name "$E2E_STACK_NAME")
edition=${E2E_EDITION:-community}
runner=${E2E_RUNNER:-docker}
ttl_args=()
drop_command="${E2E_RUNNER:+E2E_RUNNER=$E2E_RUNNER }${E2E_STACK_NAME:+E2E_STACK_NAME=$E2E_STACK_NAME }ui/scripts/e2e.sh down"
[ -n "${E2E_KEEP_TTL:-}" ] && ttl_args=(--ttl "$E2E_KEEP_TTL")

case $runner in
  host | docker) ;;
  *)
    echo "E2E_RUNNER must be host or docker, not '$runner'" >&2
    exit 1
    ;;
esac

compose_run() {
  "$REPO_ROOT/bin/docker-compose" run --rm -T "$@"
}

require_tools_services() {
  local services
  services=$("$REPO_ROOT/bin/docker-compose" --profile tools config --services) || exit 1
  grep -qx test <<<"$services" && return
  echo "the docker runner needs the test and e2e services from docker-compose.dev.yml: set" \
    "SHELLHUB_ENV=development in .env.override, or run with E2E_RUNNER=host" >&2
  exit 1
}

stack() {
  if [ "$runner" = host ]; then
    (cd "$REPO_ROOT/tests" && go run ./cmd/stack "$@")
  else
    local run_args=(-w "$REPO_ROOT/tests")
    local var
    for var in STRIPE_SECRET_KEY STRIPE_PRICE_ID SHELLHUB_STRIPE_PUBLISHABLE_KEY; do
      run_args+=(-e "$var")
    done
    compose_run "${run_args[@]}" test go run ./cmd/stack "$@"
  fi
}

teardown_interrupted() {
  echo "teardown interrupted; drop it with: $drop_command" >&2
  exit "$1"
}

finish_test() {
  local status=$?
  [ -z "$executed_dir" ] || rm -rf "$executed_dir"
  trap 'teardown_interrupted 129' HUP
  trap 'teardown_interrupted 130' INT
  trap 'teardown_interrupted 143' TERM
  if [ -z "${E2E_KEEP:-}" ]; then
    stack down ${name_args[@]+"${name_args[@]}"} || echo "could not tear the stack down; drop it with: $drop_command" >&2
  elif [ -n "${E2E_BASE_URL:-}" ]; then
    echo "stack '$E2E_COMPOSE_PROJECT' ($E2E_EDITION) kept at $E2E_BASE_URL until ${E2E_STACK_EXPIRES:-?}; drop it with: $drop_command" >&2
  fi
  exit "$status"
}

stop_playwright() {
  [ -n "${playwright_pid:-}" ] || return 0
  kill -TERM -- "-$playwright_pid" 2>/dev/null || true
  wait "$playwright_pid" 2>/dev/null || true
}

stack_bin="$REPO_ROOT/tests/.stack/bin/stack"
executed_root="$REPO_ROOT/ui/apps/console/.e2e-executed"
executed_dir=

report_executed() {
  local record status passed=0 flaky=0
  for record in "$executed_dir"/*; do
    [ -f "$record" ] || continue
    read -r status <"$record"
    [ "$status" = passed ] || continue
    case $record in
      *.0) passed=$((passed + 1)) ;;
      *) flaky=$((flaky + 1)) ;;
    esac
  done
  if [ $((passed + flaky)) -eq 0 ]; then
    echo "no test ran: 0 executed" >&2
    return 1
  fi
  echo "$passed passed, $flaky flaky (passed on retry)"
}

build_stack() {
  if [ "$runner" = host ]; then
    (cd "$REPO_ROOT/tests" && CGO_ENABLED=0 go build -o "$stack_bin" ./cmd/stack)
    return
  fi

  compose_run -w "$REPO_ROOT/tests" -e CGO_ENABLED=0 test go build -o "$stack_bin" ./cmd/stack
}

playwright() {
  if [ "$runner" = host ]; then
    (cd "$REPO_ROOT/ui/apps/console" && npx playwright test "$@")
    return
  fi

  compose_run \
    -e E2E_COMPOSE_PROJECT -e E2E_BASE_URL -e E2E_EDITION -e E2E_ADMIN_USER -e E2E_ADMIN_PASSWORD -e E2E_ADMIN_NAMESPACE \
    -e E2E_AGENT_IMAGE -e E2E_ACCOUNT_LOCKOUT_BASE_MS -e E2E_MAILPIT_URL \
    -e E2E_STACK_BIN -e E2E_STACK_NAME -e E2E_STACK_DIR \
    -e E2E_EXPIRED_LICENSE -e E2E_LICENSE_ISSUER_KEY \
    -e E2E_EXECUTED_DIR \
    -e CI \
    e2e npx playwright test "$@"
}

if [ "$runner" = docker ]; then
  require_tools_services
fi

case "${1:-test}" in
  up)
    shift
    build_stack >&2
    stack up --edition "$edition" ${ttl_args[@]+"${ttl_args[@]}"} ${name_args[@]+"${name_args[@]}"} "$@" | grep '^export '
    echo "export E2E_STACK_BIN=$stack_bin"
    ;;
  down)
    stack down ${name_args[@]+"${name_args[@]}"}
    ;;
  test)
    shift
    playwright_args=()
    for arg; do
      case $arg in
        --edition=*) edition=${arg#*=} ;;
        --pass-with-no-tests | --pass-with-no-tests=*)
          echo "$arg is refused: a run that executes no test fails" >&2
          exit 2
          ;;
        --list | --help | -h)
          echo "$arg runs no test, so test refuses it; run 'up', then npx playwright test $arg" >&2
          exit 2
          ;;
        *) playwright_args+=("$arg") ;;
      esac
    done
    trap finish_test EXIT
    trap 'stop_playwright; exit 129' HUP
    trap 'stop_playwright; exit 130' INT
    trap 'stop_playwright; exit 143' TERM
    build_stack >&2
    env=$(stack up --edition "$edition" ${ttl_args[@]+"${ttl_args[@]}"} ${name_args[@]+"${name_args[@]}"}) || exit $?
    eval "$(echo "$env" | grep '^export ')"
    export E2E_STACK_BIN=$stack_bin
    mkdir -p "$executed_root"
    executed_dir=$(mktemp -d "$executed_root/XXXXXX")
    chmod 0777 "$executed_dir"
    export E2E_EXECUTED_DIR=$executed_dir
    set -m
    playwright ${playwright_args[@]+"${playwright_args[@]}"} </dev/null &
    playwright_pid=$!
    set +m
    status=0
    wait "$playwright_pid" || status=$?
    [ "$status" -eq 0 ] || exit "$status"
    report_executed || exit 1
    ;;
  *)
    echo "Usage: $0 {up [stack flags]|down|test [--edition=<edition>] [playwright args]}" >&2
    exit 1
    ;;
esac
