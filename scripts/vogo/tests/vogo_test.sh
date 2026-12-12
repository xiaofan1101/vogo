#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../../.." && pwd)"
VOGO_SCRIPT="$REPO_ROOT/scripts/vogo/vogo.sh"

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

assert_before() {
  local output="$1" first="$2" second="$3"
  assert_contains "$output" "$first"
  assert_contains "$output" "$second"
  local after_first="${output#*"$first"}"
  assert_contains "$after_first" "$second"
}

bash -n "$VOGO_SCRIPT"
grep -q 'if ! is_running "$component"; then' "$VOGO_SCRIPT" || fail "stop must verify the PID still belongs to the managed component"
grep -q '^/.dev/$' "$REPO_ROOT/.gitignore" || fail "development build and runtime artifacts must be ignored"

frontend_production_env="$REPO_ROOT/apps/web-antd-vogo/.env.production"
grep -q '^VITE_BASE=/admin/$' "$frontend_production_env" || fail "embedded frontend must be built for the Server /admin/ path"
grep -q 'resource/public/admin' "$REPO_ROOT/apps/server/internal/router/server.go" || fail "Server must serve the standard packed admin resource path"

task_dockerfile="$REPO_ROOT/apps/agent/task/Dockerfile"
grep -q 'ENTRYPOINT .*vogo-agent-task' "$task_dockerfile" || fail "Task Agent binary must follow the vogo-agent-<type> naming convention"

agent_client_module="$REPO_ROOT/apps/agent/client/go.mod"
[[ -f "$agent_client_module" ]] || fail "shared Agent gateway code must live under apps/agent/client"
grep -q '^module vogo-agent-client$' "$agent_client_module" || fail "shared Agent module must be named vogo-agent-client"
[[ ! -e "$REPO_ROOT/apps/agent/sdk" ]] || fail "legacy apps/agent/sdk directory must be removed"
grep -q '^\s*\./client$' "$REPO_ROOT/apps/agent/go.work" || fail "Agent workspace must include the client module"
grep -q 'COPY --chmod=0555 .*AGENT_BINARY.* /app/vogo-agent-task' "$task_dockerfile" || fail "Task Agent image must consume a downloaded environment-specific binary"
grep -q 'go build' "$task_dockerfile" && fail "deployment image must not compile an Agent or require Go"
grep -q -- '-config' "$task_dockerfile" && fail "deployment image must not require an external Agent config file"
grep -q '\*/client|\*/common' "$VOGO_SCRIPT" || fail "shared Agent client module must not be discovered as an executable Agent"
grep -q 'gf pack' "$VOGO_SCRIPT" || fail "release build must pack immutable Agent resources with GoFrame"
grep -q 'VOGO_AGENT_SERVER_CA' "$VOGO_SCRIPT" || fail "release build must require the public Server root CA"
grep -q 'VOGO_AGENT_BASE_CONFIG must point' "$VOGO_SCRIPT" || fail "release build must require an explicit immutable SaaS Agent configuration"

# build/package pack exactly one environment's Server config, chosen by name; the name is required.
deploy_fixture="$(mktemp -d)"
printf 'system:\n  mode: product\n' > "$deploy_fixture/config.prod.aws.main.yaml"
printf 'system:\n  mode: product\n' > "$deploy_fixture/config.prod.aliyun.main.yaml"
missing_env_output="$(VOGO_SERVER_DEPLOY_DIR="$deploy_fixture" "$VOGO_SCRIPT" --dry-run build 2>&1)" && fail "build without an environment name must fail"
assert_contains "$missing_env_output" "missing environment name"
invalid_env_output="$(VOGO_SERVER_DEPLOY_DIR="$deploy_fixture" "$VOGO_SCRIPT" --dry-run package ../prod 2>&1)" && fail "an environment name with a path must fail"
assert_contains "$invalid_env_output" "invalid environment name"
unknown_env_output="$(VOGO_SERVER_DEPLOY_DIR="$deploy_fixture" "$VOGO_SCRIPT" --dry-run build staging 2>&1)" && fail "an environment without a config file must fail"
assert_contains "$unknown_env_output" "$deploy_fixture/config.staging.yaml"
assert_not_contains "$unknown_env_output" "build frontend"

build_output="$(VOGO_SERVER_DEPLOY_DIR="$deploy_fixture" "$VOGO_SCRIPT" --dry-run build prod.aws.main)"
assert_contains "$build_output" "stage Server config: prod.aws.main"
assert_contains "$build_output" "$deploy_fixture/config.prod.aws.main.yaml"
assert_contains "$build_output" "staging\\>/manifest/config/config.yaml"
assert_contains "$build_output" "gf pack \\<staging\\>/manifest\\,\\<staging\\>/resource"
assert_before "$build_output" "stage Server config: prod.aws.main" "pack frontend into Server with GoFrame"
assert_before "$build_output" "pack frontend into Server with GoFrame" "verify embedded Server config"
assert_contains "$build_output" "VOGO_VERIFY_PACKED_CONFIG=$deploy_fixture/config.prod.aws.main.yaml"
assert_not_contains "$build_output" "config.prod.aliyun.main.yaml"
assert_contains "$build_output" "builds/prod.aws.main-"
assert_contains "$build_output" "build frontend"
assert_contains "$build_output" "build portal"
assert_contains "$build_output" "$REPO_ROOT/apps/portal/dist/."
assert_contains "$build_output" "resource/public/portal/"
assert_contains "$build_output" "pack frontend into Server with GoFrame"
assert_contains "$build_output" "verify embedded frontend"
assert_contains "$build_output" "build Server with embedded frontend"
# The release Server is compiled by gf build for linux/amd64; gf build stamps the version (-v), commit and
# UTC build time (TZ=UTC) that buildinfo reads (vogo-server version).
assert_contains "$build_output" "run_in_server_dir env TZ=UTC gf build main.go -ew -s linux -a amd64 -v "
assert_contains "$build_output" "--extra=-trimpath"
assert_not_contains "$build_output" "go -C $REPO_ROOT/apps/server build"
assert_contains "$build_output" "pack immutable Agent resources: task"
assert_contains "$build_output" "vogo-agent-task-linux-amd64"
assert_contains "$build_output" "activate release"
assert_not_contains "$build_output" "Dockerfile"
assert_not_contains "$build_output" "copy frontend artifact"
assert_not_contains "$build_output" "agent_ca.key"
assert_not_contains "$build_output" "apps/server/manifest/config"

# make build ENV=<env> builds only the release Server (frontends + that environment's config) with gf build.
grep -q '^build: cli.install$' "$REPO_ROOT/apps/server/hack/hack.mk" || fail "make build must stay the Server release entry"
grep -q 'vogo.sh server "$(ENV)"' "$REPO_ROOT/apps/server/hack/hack.mk" || fail "make build must run the shared release Server build"
grep -Eq '^[[:space:]]*packSrc:' "$REPO_ROOT/apps/server/hack/config.yaml" && fail "gf build must not pack manifest itself: it would embed the local development config"
server_output="$(VOGO_SERVER_DEPLOY_DIR="$deploy_fixture" "$VOGO_SCRIPT" --dry-run server prod.aws.main)"
assert_contains "$server_output" "build frontend"
assert_contains "$server_output" "build portal"
assert_contains "$server_output" "stage Server config: prod.aws.main"
assert_contains "$server_output" "verify embedded Server config"
assert_contains "$server_output" "gf build main.go -ew -s linux -a amd64"
assert_contains "$server_output" "-o $REPO_ROOT/dist/vogo/server/prod.aws.main/vogo-server"
assert_not_contains "$server_output" "Agent"
assert_not_contains "$server_output" "activate release"
missing_server_env="$(VOGO_SERVER_DEPLOY_DIR="$deploy_fixture" "$VOGO_SCRIPT" --dry-run server 2>&1)" && fail "server without an environment name must fail"
assert_contains "$missing_server_env" "missing environment name"

package_output="$(VOGO_SERVER_DEPLOY_DIR="$deploy_fixture" "$VOGO_SCRIPT" --dry-run package prod.aliyun.main)"
assert_contains "$package_output" "create package vogo-prod.aliyun.main-"
assert_contains "$package_output" "-linux-amd64.tar.gz"
assert_contains "$package_output" "$deploy_fixture/config.prod.aliyun.main.yaml"
assert_not_contains "$package_output" "config.prod.aws.main.yaml"
assert_contains "$package_output" ".tar.gz"
assert_contains "$package_output" "server/vogo-server agents VERSION RUNNING.md"
assert_not_contains "$package_output" "server/vogo-server web"
assert_not_contains "$package_output" "agent_ca.key"
rm -rf -- "$deploy_fixture"

default_dev_output="$($VOGO_SCRIPT --dry-run)"
assert_contains "$default_dev_output" "$REPO_ROOT/.dev/pki"
assert_not_contains "$default_dev_output" "$REPO_ROOT/.vogo/pki"

dev_fixture="$(mktemp -d)"
run_output="$(VOGO_DEV_DIR="$dev_fixture/dev" VOGO_DEV_PKI_DIR="$dev_fixture/pki" "$VOGO_SCRIPT" --dry-run)"
assert_contains "$run_output" "prepare development directories"
assert_contains "$run_output" "build development frontend"
assert_contains "$run_output" "build development portal"
assert_contains "$run_output" "pack frontend into Server with GoFrame"
assert_contains "$run_output" "build development Server"
assert_contains "$run_output" "$dev_fixture/dev/server/vogo-server"
assert_contains "$run_output" "pack development Agent resources: task"
assert_contains "$run_output" "build development Agent template: task"
assert_contains "$run_output" "$dev_fixture/dev/.build-dry-run/templates/vogo-agent-task-"
assert_contains "$run_output" "append development Agent bootstrap: task"
assert_contains "$run_output" "$dev_fixture/dev/agents/vogo-agent-task"
assert_contains "$run_output" "start server"
# The local Server reads every setting from a config file: run mode from system.mode, Agent gateway
# settings from the generated copy of the local config. Nothing goes through environment variables.
assert_contains "$run_output" "write development Server config: $dev_fixture/dev/runtime/server-config/config.yaml"
assert_contains "$run_output" "certFile $dev_fixture/pki/server-fullchain.crt"
assert_contains "$run_output" "templateDir $dev_fixture/dev/templates"
assert_contains "$run_output" "--gf.gcfg.path=$dev_fixture/dev/runtime/server-config"
assert_before "$run_output" "write development Server config" "start server"
assert_not_contains "$run_output" "GF_GMODE"
assert_not_contains "$run_output" "GF_GCFG_PATH"
assert_not_contains "$run_output" "VOGO_AGENT_MANAGER"
assert_contains "$run_output" "start agent-vogo-agent-task"
assert_before "$run_output" "verify development Agent: task" "stop agent-vogo-agent-task"
assert_before "$run_output" "stop agent-vogo-agent-task" "stop server"
assert_before "$run_output" "stop server" "activate development Server"
assert_before "$run_output" "activate development Server" "start server"
assert_not_contains "$run_output" "gf run"
assert_not_contains "$run_output" "start frontend"
assert_not_contains "$run_output" "dev:antd-vogo"
assert_not_contains "$run_output" "vite preview"
assert_not_contains "$run_output" "release is not built"
assert_not_contains "$run_output" "no runnable Agents found"
run_alias_output="$(VOGO_DEV_DIR="$dev_fixture/dev" VOGO_DEV_PKI_DIR="$dev_fixture/pki" "$VOGO_SCRIPT" --dry-run run)"
assert_contains "$run_alias_output" "build development frontend"
assert_contains "$run_alias_output" "start server"
assert_contains "$run_alias_output" "start agent-vogo-agent-task"
assert_before "$run_alias_output" "stop server" "start server"
grep -q 'VOGO_AGENT_BEARER_TOKEN is not accepted' "$VOGO_SCRIPT" || fail "launcher must not leak an ambient Agent token to Server or frontend"

status_output="$(VOGO_DEV_DIR="$dev_fixture/dev" "$VOGO_SCRIPT" --dry-run status)"
assert_contains "$status_output" "server"
assert_contains "$status_output" "agent-vogo-agent-task"
assert_not_contains "$status_output" "frontend"

stop_output="$(VOGO_DEV_DIR="$dev_fixture/dev" "$VOGO_SCRIPT" --dry-run stop)"
assert_contains "$stop_output" "stop server"
assert_contains "$stop_output" "stop agent-vogo-agent-task"
assert_not_contains "$stop_output" "frontend"
rm -rf -- "$dev_fixture"

if ps -p $$ -o command= >/dev/null 2>&1; then
  managed_fixture="$(mktemp -d)"
  cleanup_managed_fixture() {
    local pid_file managed_pid
    for pid_file in "$managed_fixture/dev/runtime/pids"/*.pid; do
      [[ -r "$pid_file" ]] || continue
      IFS= read -r managed_pid < "$pid_file" || managed_pid=""
      [[ "$managed_pid" =~ ^[0-9]+$ ]] && kill "$managed_pid" 2>/dev/null || true
    done
    rm -rf -- "$managed_fixture"
  }
  trap cleanup_managed_fixture EXIT
  mkdir -p "$managed_fixture/dev/server" "$managed_fixture/dev/agents" "$managed_fixture/server-config" "$managed_fixture/pki"
  printf '%s\n' '#!/usr/bin/env bash' "trap 'exit 0' TERM INT" 'while :; do sleep 1; done' > "$managed_fixture/process"
  chmod 0555 "$managed_fixture/process"
  cp "$REPO_ROOT/apps/server/manifest/config/config.yaml" "$managed_fixture/server-config/config.yaml"
  cp "$managed_fixture/process" "$managed_fixture/dev/server/vogo-server"
  cp "$managed_fixture/process" "$managed_fixture/dev/agents/vogo-agent-task"
  for pki_file in server-ca.crt server-fullchain.crt server.key agent-client-ca.crt agent-client-ca.key; do
    printf '%s\n' fixture > "$managed_fixture/pki/$pki_file"
  done

  VOGO_DEV_DIR="$managed_fixture/dev" VOGO_DEV_PKI_DIR="$managed_fixture/pki" \
    VOGO_DEV_SKIP_BUILD=1 VOGO_DEV_SKIP_HEALTHCHECK=1 \
    VOGO_SERVER_CONFIG="$managed_fixture/server-config" \
    "$VOGO_SCRIPT" >/dev/null
  managed_status="$(VOGO_DEV_DIR="$managed_fixture/dev" "$VOGO_SCRIPT" status)"
  assert_contains "$managed_status" "server"
  assert_contains "$managed_status" "agent-vogo-agent-task"
  server_pid="$(<"$managed_fixture/dev/runtime/pids/server.pid")"
  task_agent_pid="$(<"$managed_fixture/dev/runtime/pids/agent-vogo-agent-task.pid")"
  VOGO_DEV_DIR="$managed_fixture/dev" VOGO_DEV_PKI_DIR="$managed_fixture/pki" \
    VOGO_DEV_SKIP_BUILD=1 VOGO_DEV_SKIP_HEALTHCHECK=1 \
    VOGO_SERVER_CONFIG="$managed_fixture/server-config" \
    "$VOGO_SCRIPT" >/dev/null
  for managed_pid in "$server_pid" "$task_agent_pid"; do
    kill -0 "$managed_pid" 2>/dev/null && fail "restart left the old managed process running: $managed_pid"
  done
  [[ "$(<"$managed_fixture/dev/runtime/pids/server.pid")" != "$server_pid" ]] || fail "restart did not replace Server PID"
  [[ "$(<"$managed_fixture/dev/runtime/pids/agent-vogo-agent-task.pid")" != "$task_agent_pid" ]] || fail "restart did not replace Agent PID"
  server_pid="$(<"$managed_fixture/dev/runtime/pids/server.pid")"
  task_agent_pid="$(<"$managed_fixture/dev/runtime/pids/agent-vogo-agent-task.pid")"
  VOGO_DEV_DIR="$managed_fixture/dev" "$VOGO_SCRIPT" stop >/dev/null
  for managed_pid in "$server_pid" "$task_agent_pid"; do
    kill -0 "$managed_pid" 2>/dev/null && fail "stop left a managed process running: $managed_pid"
  done
  trap - EXIT
  cleanup_managed_fixture
fi

runtime_fixture="$(mktemp -d)"
sleep 30 &
unrelated_pid=$!
cleanup_fixture() {
  kill "$unrelated_pid" 2>/dev/null || true
  wait "$unrelated_pid" 2>/dev/null || true
  rm -rf -- "$runtime_fixture"
}
trap cleanup_fixture EXIT
mkdir -p "$runtime_fixture/dev/runtime/pids"
printf '%s\n' "$unrelated_pid" > "$runtime_fixture/dev/runtime/pids/server.pid"
VOGO_DEV_DIR="$runtime_fixture/dev" VOGO_RELEASE_DIR="$runtime_fixture/release" "$VOGO_SCRIPT" stop >/dev/null
kill -0 "$unrelated_pid" 2>/dev/null || fail "stop terminated an unrelated process from a stale PID file"
trap - EXIT
cleanup_fixture

if "$VOGO_SCRIPT" --dry-run unsupported >/dev/null 2>&1; then
  fail "unsupported command should fail"
fi

bash "$SCRIPT_DIR/vogo_restart_test.sh"
printf 'PASS: scripts/vogo/vogo.sh contract\n'
