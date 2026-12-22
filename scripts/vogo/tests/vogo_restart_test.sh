#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../../.." && pwd)"

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  exit 1
}

assert_before() {
  local output="$1" first="$2" second="$3"
  [[ "$output" == *"$first"* ]] || fail "missing event: $first"
  local following="${output#*"$first"}"
  [[ "$following" == *"$second"* ]] || fail "expected $first before $second"
}

if ! ps -p $$ -o command= >/dev/null 2>&1; then
  printf 'SKIP: restart process tests require ps access\n'
  exit 0
fi

fixture="$(mktemp -d)"
project="$fixture/project"
launcher="$project/scripts/vogo/vogo.sh"
export VOGO_DEV_DIR="$fixture/dev"
export VOGO_DEV_PKI_DIR="$fixture/pki"
export VOGO_RUNTIME_DIR="$VOGO_DEV_DIR/runtime"
export VOGO_AGENT_RUN_DIR="$VOGO_DEV_DIR/agents"
export VOGO_AGENT_TEMPLATE_DIR="$VOGO_DEV_DIR/templates"
export VOGO_SERVER_CONFIG="$project/server/manifest/config"
export VOGO_DEV_SKIP_BUILD=0 VOGO_DEV_SKIP_HEALTHCHECK=1 VOGO_VERSION=restart-test
export VOGO_TEST_EVENTS="$fixture/events"
export VOGO_TEST_PROCESS="$fixture/process"
export VOGO_TEST_PACKER="$fixture/packer"
unset VOGO_AGENT_BEARER_TOKEN

cleanup() {
  [[ ! -f "$launcher" ]] || bash "$launcher" stop >/dev/null 2>&1 || true
  rm -rf -- "$fixture"
}
trap cleanup EXIT

mkdir -p "$project/scripts/vogo/config" "$project/server/internal/packed" \
  "$project/server/resource" "$VOGO_SERVER_CONFIG" \
  "$project/agent/task/internal/packed" "$project/agent/bundle" "$project/web" \
  "$fixture/bin" "$VOGO_DEV_PKI_DIR"
cp "$REPO_ROOT/scripts/vogo/vogo.sh" "$launcher"
touch "$project/agent/task/go.mod" "$project/agent/task/main.go"
printf 'fixture\n' > "$project/scripts/vogo/config/agent-task.dev.yaml"
cp "$REPO_ROOT/server/manifest/config/config.yaml" "$VOGO_SERVER_CONFIG/config.yaml"
for name in server-ca.crt server-fullchain.crt server.key agent-client-ca.crt agent-client-ca.key; do
  printf 'fixture\n' > "$VOGO_DEV_PKI_DIR/$name"
done

# Exercise real process replacement while keeping builds, services and all data in this fixture.
cat > "$VOGO_TEST_PROCESS" <<'EOF'
#!/usr/bin/env bash
if [[ "${1:-}" == -health-check ]]; then
  printf 'verify\n' >> "$VOGO_TEST_EVENTS"
  exit 0
fi
component="$(basename "$0")"
printf 'start %s %s\n' "$component" "$$" >> "$VOGO_TEST_EVENTS"
trap 'printf "stop %s %s\n" "$component" "$$" >> "$VOGO_TEST_EVENTS"; exit 0' TERM INT
while :; do sleep 0.1; done
EOF

cat > "$VOGO_TEST_PACKER" <<'EOF'
#!/usr/bin/env bash
set -eu
while (($#)); do
  case "$1" in
    -input) input="$2" ;;
    -output) output="$2" ;;
  esac
  shift 2
done
cp "$input" "$output"
chmod 0755 "$output"
EOF

cat > "$fixture/bin/pnpm" <<'EOF'
#!/usr/bin/env bash
set -eu
printf 'frontend\n' >> "$VOGO_TEST_EVENTS"
# pnpm 按当前目录切换到项目要求的版本，在 web/ 外面用 --dir 调用会用成全局版本。
[ "${PWD##*/}" = web ] || { echo "pnpm must run inside web/, got $PWD" >&2; exit 1; }
[ "$1" = --filter ] || exit 2
case "$2" in
  @vben/web-antd-vogo) app=web-antd-vogo ;;
  @vben/portal) app=portal ;;
  *) exit 2 ;;
esac
mkdir -p "apps/$app/dist"
printf '<html>%s</html>\n' "$app" > "apps/$app/dist/index.html"
EOF

cat > "$fixture/bin/gf" <<'EOF'
#!/usr/bin/env bash
set -eu
if [[ "$1" == build ]]; then
  while (($#)); do
    if [[ "$1" == -o ]]; then output="$2"; break; fi
    shift
  done
  printf 'build %s\n' "$output" >> "$VOGO_TEST_EVENTS"
  mkdir -p "$(dirname "$output")"
  cp "$VOGO_TEST_PROCESS" "$output"
  printf '\n# fixture build %s\n' "${VOGO_TEST_BUILD_VERSION:-1}" >> "$output"
  chmod 0755 "$output"
  exit 0
fi
[[ "$1" == pack ]] || exit 2
[[ ! -e "$3" ]] || { printf 'unexpected overwrite confirmation\n' >&2; exit 3; }
if [[ "$2" == */resource && "$2" != *,* ]]; then
  grep -q 'web-antd-vogo' "$2/public/admin/index.html"
  grep -q 'portal' "$2/public/portal/index.html"
fi
printf 'pack\n' >> "$VOGO_TEST_EVENTS"
printf 'package packed\n' > "$3"
EOF

cat > "$fixture/bin/go" <<'EOF'
#!/usr/bin/env bash
set -eu
if [[ "$1" == env ]]; then
  case "$2" in GOOS) printf 'linux\n' ;; GOARCH) printf 'amd64\n' ;; *) exit 2 ;; esac
  exit 0
fi
[[ "$1" == -C ]] || exit 2
module="$2"
shift 2
[[ "$1" != test ]] || exit 0
[[ "$1" == build ]] || exit 2
while (($#)); do
  if [[ "$1" == -o ]]; then output="$2"; break; fi
  shift
done
printf 'build %s\n' "$output" >> "$VOGO_TEST_EVENTS"
if [[ "$module" == */agent/task && "${VOGO_TEST_FAIL_BUILD:-0}" == 1 ]]; then exit 9; fi
mkdir -p "$(dirname "$output")"
if [[ "$output" == */vogo-agent-pack ]]; then
  cp "$VOGO_TEST_PACKER" "$output"
else
  cp "$VOGO_TEST_PROCESS" "$output"
fi
printf '\n# fixture build %s\n' "${VOGO_TEST_BUILD_VERSION:-1}" >> "$output"
chmod 0755 "$output"
EOF
chmod 0755 "$fixture/bin/"* "$VOGO_TEST_PROCESS" "$VOGO_TEST_PACKER"
export PATH="$fixture/bin:$PATH"

run_fixture() {
  bash "$launcher" "$@" </dev/null
}

# A running Server build owns the generated file while its process (recorded in the lock) is alive.
# Refuse to replace or clean it.
server_pack="$project/server/internal/packed/zz_build_pack_data.go"
server_pack_lock="$server_pack.lock"
sleep 300 &
busy_build=$!
printf 'busy build\n' > "$server_pack"
printf '%s\n' "$busy_build" > "$server_pack_lock"
if run_fixture > "$fixture/busy.log" 2>&1; then
  fail 'concurrent Server build should fail'
fi
grep -q 'another resource build is in progress' "$fixture/busy.log" || fail 'missing build conflict'
[[ "$(<"$server_pack")" == 'busy build' ]] || fail 'another build lost its resource file'
kill "$busy_build" 2>/dev/null || true
wait "$busy_build" 2>/dev/null || true

# A build killed with SIGKILL or a power loss leaves the file and its lock behind. Once the recorded
# process is gone they are leftovers: the next build removes them instead of failing for good.
if ! run_fixture > "$fixture/leftover.log" 2>&1; then
  cat "$fixture/leftover.log" >&2
  fail 'a build after an interrupted one should succeed'
fi
grep -q 'removing resources left by an interrupted build' "$fixture/leftover.log" || fail 'leftover resources were not reported'
[[ ! -e "$server_pack" && ! -e "$server_pack_lock" ]] || fail 'the interrupted build left resources behind'

seed_agent_pack() {
  printf 'previous generated resource\n' > "$project/agent/task/internal/packed/zz_build_pack_data.go"
}

seed_agent_pack
: > "$VOGO_TEST_EVENTS"
run_fixture > "$fixture/first.log"
server_pid="$(<"$VOGO_RUNTIME_DIR/pids/server.pid")"
# The local Server gets its Agent gateway settings from a generated copy of the local config, not from
# environment variables; the rest of the config (run mode, database, ...) is copied unchanged.
runtime_config="$VOGO_RUNTIME_DIR/server-config/config.yaml"
grep -q "^  enabled: true$" "$runtime_config" || fail 'local Server config must enable the Agent gateway'
grep -q "^  address: '127.0.0.1:8443'$" "$runtime_config" || fail 'local Agent gateway must listen on 127.0.0.1:8443'
grep -q "^    certFile: '$VOGO_DEV_PKI_DIR/server-fullchain.crt'$" "$runtime_config" || fail 'local Agent gateway must use the development certificate'
grep -q "^    keyFile: '$VOGO_DEV_PKI_DIR/server.key'$" "$runtime_config" || fail 'local Agent gateway must use the development key'
grep -q "^    templateDir: '$VOGO_AGENT_TEMPLATE_DIR'$" "$runtime_config" || fail 'local Server must download Agent templates from the development directory'
grep -q '^  mode: develop$' "$runtime_config" || fail 'local Server config must keep system.mode from the local config'
diff <(grep -v -e '^  enabled:' -e '^  address:' -e '^    certFile:' -e '^    keyFile:' -e '^    templateDir:' "$VOGO_SERVER_CONFIG/config.yaml") \
  <(grep -v -e '^  enabled:' -e '^  address:' -e '^    certFile:' -e '^    keyFile:' -e '^    templateDir:' "$runtime_config") >/dev/null \
  || fail 'local Server config must only change the Agent gateway settings'
agent_pid="$(<"$VOGO_RUNTIME_DIR/pids/agent-vogo-agent-task.pid")"
mkdir -p "$VOGO_DEV_DIR/server/logs" "$VOGO_AGENT_RUN_DIR/vogo/agent/task"
printf 'keep Server logs\n' > "$VOGO_DEV_DIR/server/logs/keep"
printf 'keep Agent identity\n' > "$VOGO_AGENT_RUN_DIR/vogo/agent/task/agent-id"

[[ ! -e "$server_pack" ]] || fail 'completed Server build left a resource file'
seed_agent_pack
: > "$VOGO_TEST_EVENTS"
VOGO_TEST_BUILD_VERSION=2 run_fixture > "$fixture/restart.log"
events="$(<"$VOGO_TEST_EVENTS")"
assert_before "$events" verify "stop vogo-agent-task $agent_pid"
assert_before "$events" "stop vogo-agent-task $agent_pid" "stop vogo-server $server_pid"
assert_before "$events" "stop vogo-server $server_pid" 'start vogo-server'
assert_before "$events" 'start vogo-server' 'start vogo-agent-task'
for pid in "$server_pid" "$agent_pid"; do
  kill -0 "$pid" 2>/dev/null && fail "restart kept the old process alive: $pid"
done
[[ "$(<"$VOGO_RUNTIME_DIR/pids/server.pid")" != "$server_pid" ]] || fail 'Server PID did not change'
[[ "$(<"$VOGO_RUNTIME_DIR/pids/agent-vogo-agent-task.pid")" != "$agent_pid" ]] || fail 'Agent PID did not change'
[[ "$(<"$VOGO_DEV_DIR/server/logs/keep")" == 'keep Server logs' ]] || fail 'Server logs were overwritten'
[[ "$(<"$VOGO_AGENT_RUN_DIR/vogo/agent/task/agent-id")" == 'keep Agent identity' ]] || fail 'Agent identity was overwritten'

server_pid="$(<"$VOGO_RUNTIME_DIR/pids/server.pid")"
agent_pid="$(<"$VOGO_RUNTIME_DIR/pids/agent-vogo-agent-task.pid")"
cp "$VOGO_DEV_DIR/server/vogo-server" "$fixture/previous-server"
cp "$VOGO_AGENT_RUN_DIR/vogo-agent-task" "$fixture/previous-agent"
: > "$VOGO_TEST_EVENTS"
if VOGO_TEST_FAIL_BUILD=1 VOGO_TEST_BUILD_VERSION=3 run_fixture > "$fixture/failed-build.log" 2>&1; then
  fail 'Agent build failure should fail the launcher'
fi
for pid in "$server_pid" "$agent_pid"; do
  kill -0 "$pid" 2>/dev/null || fail 'build failure stopped an existing service'
done
[[ "$(<"$VOGO_RUNTIME_DIR/pids/server.pid")" == "$server_pid" ]] || fail 'build failure changed Server PID'
[[ "$(<"$VOGO_RUNTIME_DIR/pids/agent-vogo-agent-task.pid")" == "$agent_pid" ]] || fail 'build failure changed Agent PID'
cmp -s "$VOGO_DEV_DIR/server/vogo-server" "$fixture/previous-server" || fail 'failed build replaced Server executable'
cmp -s "$VOGO_AGENT_RUN_DIR/vogo-agent-task" "$fixture/previous-agent" || fail 'failed build replaced Agent executable'
[[ "$(<"$VOGO_TEST_EVENTS")" != *'stop '* ]] || fail 'failed build attempted to stop services'
[[ -z "$(find "$VOGO_DEV_DIR" -maxdepth 1 -name '.build.*' -print)" ]] || fail 'temporary build directory was not cleaned'

# Simulate a stop timeout without signalling a real process or waiting 30 seconds.
printf '424242\n' > "$fixture/server.pid"
export VOGO_TEST_PID_FILE="$fixture/server.pid"
if bash -c '
  source "$1" help >/dev/null
  component_pid_files() { printf "%s\n" "$VOGO_TEST_PID_FILE"; }
  is_running() { return 0; }
  kill() { return 0; }
  sleep() { SECONDS=$((SECONDS + 31)); }
  stop_all
' _ "$launcher" > "$fixture/failed-stop.log" 2>&1; then
  fail 'stop timeout must fail'
fi
[[ -f "$VOGO_TEST_PID_FILE" ]] || fail 'stop timeout removed the live PID file'
[[ "$(<"$fixture/failed-stop.log")" == *'did not stop within 30 seconds'* ]] || fail 'stop timeout was not exercised'

if stop_output="$(bash -c '
  source "$1" help >/dev/null
  DRY_RUN=true
  stop_all() { return 1; }
  run_all
' _ "$launcher" 2>&1)"; then
  fail 'restart must fail when old services cannot stop'
fi
[[ "$stop_output" == *'refusing to replace or start executables'* ]] || fail 'missing stop failure explanation'
[[ "$stop_output" != *'activate development Server'* && "$stop_output" != *'start server:'* ]] || fail 'stop failure activated new services'

printf 'PASS: Vogo rebuild, restart and failure protection\n'
