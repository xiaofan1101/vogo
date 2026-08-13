#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." && pwd)"
VOGO_SCRIPT="$REPO_ROOT/scripts/vogo.sh"

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  exit 1
}

assert_contains() {
  local haystack="$1"
  local needle="$2"
  [[ "$haystack" == *"$needle"* ]] || fail "expected output to contain: $needle"
}

assert_not_contains() {
  local haystack="$1"
  local needle="$2"
  [[ "$haystack" != *"$needle"* ]] || fail "expected output not to contain: $needle"
}

bash -n "$VOGO_SCRIPT"
grep -q 'if ! is_running "$component"; then' "$VOGO_SCRIPT" || fail "stop must verify the PID still belongs to the managed component"

frontend_vite_config="$REPO_ROOT/apps/web-antd-vogo/vite.config.ts"
grep -q 'preview:' "$frontend_vite_config" || fail "frontend preview must proxy API requests to Server"

task_dockerfile="$REPO_ROOT/apps/agent/task/Dockerfile"
grep -q 'ENTRYPOINT .*vogo-agent-task' "$task_dockerfile" || fail "Task Agent binary must follow the vogo-agent-<type> naming convention"

agent_client_module="$REPO_ROOT/apps/agent/client/go.mod"
[[ -f "$agent_client_module" ]] || fail "shared Agent gateway code must live under apps/agent/client"
grep -q '^module vogo-agent-client$' "$agent_client_module" || fail "shared Agent module must be named vogo-agent-client"
[[ ! -e "$REPO_ROOT/apps/agent/sdk" ]] || fail "legacy apps/agent/sdk directory must be removed"
grep -q '^\s*\./client$' "$REPO_ROOT/apps/agent/go.work" || fail "Agent workspace must include the client module"
grep -q '^COPY client ./client$' "$task_dockerfile" || fail "Task Agent image must copy the client module"
grep -q '\*/client|\*/common' "$VOGO_SCRIPT" || fail "shared Agent client module must not be discovered as an executable Agent"

build_output="$($VOGO_SCRIPT --dry-run build)"
assert_contains "$build_output" "build frontend"
assert_contains "$build_output" "build server"
assert_contains "$build_output" "build agent:"
assert_contains "$build_output" "vogo-agent-task"
assert_contains "$build_output" "activate release"
assert_not_contains "$build_output" "agent_ca.key"
assert_not_contains "$build_output" "apps/server/manifest/config"

package_output="$($VOGO_SCRIPT --dry-run package)"
assert_contains "$package_output" "create package"
assert_contains "$package_output" ".tar.gz"
assert_contains "$package_output" "server/vogo-server web agents VERSION RUNNING.md"
assert_not_contains "$package_output" "agent_ca.key"

run_output="$($VOGO_SCRIPT --dry-run run)"
assert_contains "$run_output" "start server"
assert_contains "$run_output" "start frontend"
assert_contains "$run_output" "start agent:"
grep -q 'VOGO_AGENT_BEARER_TOKEN is not accepted' "$VOGO_SCRIPT" || fail "launcher must not leak an ambient Agent token to Server or frontend"

status_output="$($VOGO_SCRIPT --dry-run status)"
assert_contains "$status_output" "server"
assert_contains "$status_output" "frontend"

stop_output="$($VOGO_SCRIPT --dry-run stop)"
assert_contains "$stop_output" "stop server"
assert_contains "$stop_output" "stop frontend"

runtime_fixture="$(mktemp -d)"
sleep 30 &
unrelated_pid=$!
cleanup_fixture() {
  kill "$unrelated_pid" 2>/dev/null || true
  wait "$unrelated_pid" 2>/dev/null || true
  rm -rf -- "$runtime_fixture"
}
trap cleanup_fixture EXIT
mkdir -p "$runtime_fixture/runtime/pids"
printf '%s\n' "$unrelated_pid" > "$runtime_fixture/runtime/pids/server.pid"
VOGO_RUNTIME_DIR="$runtime_fixture/runtime" VOGO_RELEASE_DIR="$runtime_fixture/release" "$VOGO_SCRIPT" stop >/dev/null
kill -0 "$unrelated_pid" 2>/dev/null || fail "stop terminated an unrelated process from a stale PID file"
trap - EXIT
cleanup_fixture

if "$VOGO_SCRIPT" --dry-run unsupported >/dev/null 2>&1; then
  fail "unsupported command should fail"
fi

printf 'PASS: scripts/vogo.sh contract\n'
