#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd)"
RELEASE_ROOT="${VOGO_RELEASE_DIR:-$REPO_ROOT/dist/vogo}"
CURRENT_RELEASE="$RELEASE_ROOT/current"
BUILD_DIR="$CURRENT_RELEASE"
ARCHIVE_DIR="$RELEASE_ROOT/packages"
RUNTIME_DIR="${VOGO_RUNTIME_DIR:-$REPO_ROOT/.vogo/runtime}"
PID_DIR="$RUNTIME_DIR/pids"
LOG_DIR="$RUNTIME_DIR/logs"
FRONTEND_PACKAGE="@vben/web-antd-vogo"
FRONTEND_DIST="$REPO_ROOT/apps/web-antd-vogo/dist"
SERVER_DIR="$REPO_ROOT/apps/server"
SERVER_BIN="$BUILD_DIR/server/vogo-server"
DRY_RUN=false
ROLLBACK_STARTUP=false

usage() {
  cat <<'EOF'
Usage: ./scripts/vogo.sh [--dry-run] <command>

Commands:
  build       Build Server, web-antd-vogo, and every Agent Go module.
  package     Run build and create dist/vogo/packages/vogo-<platform>.tar.gz.
  run         Start the built Server, frontend preview, and every configured Agent.
  stop        Stop processes started by this script.
  status      Show the managed process status.

Options:
  --dry-run   Print resolved actions without building, starting, or stopping anything.

Environment:
  VOGO_RELEASE_DIR       Build/package root (default: dist/vogo).
  VOGO_RUNTIME_DIR       PID/log root (default: .vogo/runtime).
  VOGO_SERVER_CONFIG     Server config directory passed through GF_GCFG_PATH.
  VOGO_AGENT_CONFIG_DIR  Directory containing <agent-name>.yaml for Agents to start.
  VOGO_FRONTEND_PORT     Preview port (default: 4173).
  VOGO_VERSION           Version embedded in Go binaries and package name.
EOF
}

log() {
  printf '[vogo] %s\n' "$*"
}

die() {
  printf '[vogo] error: %s\n' "$*" >&2
  exit 1
}

rollback_startup() {
  if "$ROLLBACK_STARTUP"; then
    log "startup did not complete; stopping components started by this invocation"
    stop_all
  fi
}

run_command() {
  local description="$1"
  shift
  if "$DRY_RUN"; then
    printf '[dry-run] %s:' "$description"
    printf ' %q' "$@"
    printf '\n'
    return
  fi
  log "$description"
  "$@"
}

require_command() {
  local command_name="$1"
  if "$DRY_RUN"; then
    return
  fi
  command -v "$command_name" >/dev/null 2>&1 || die "required command is unavailable: $command_name"
}

version() {
  if [[ -n "${VOGO_VERSION:-}" ]]; then
    printf '%s' "$VOGO_VERSION"
    return
  fi
  if git -C "$REPO_ROOT" describe --tags --always --dirty >/dev/null 2>&1; then
    git -C "$REPO_ROOT" describe --tags --always --dirty
    return
  fi
  printf 'dev'
}

validate_version() {
  local value="$1"
  [[ -n "$value" ]] || die "release version must not be empty"
  case "$value" in
    *[!A-Za-z0-9._+-]*)
      die "release version contains unsupported characters: use letters, digits, dot, underscore, plus, or hyphen"
      ;;
  esac
}

safe_name() {
  local value="$1"
  value="${value#apps/agent/}"
  value="${value//\//-}"
  value="${value//[^[:alnum:]._-]/-}"
  printf '%s' "$value"
}

discover_agent_modules() {
  local module_file module_dir
  while IFS= read -r module_file; do
    module_dir="${module_file%/go.mod}"
    case "$module_dir" in
      */client|*/common|*/shared|*/pkg)
        continue
        ;;
    esac
    if [[ -f "$module_dir/main.go" ]]; then
      printf '%s\n' "$module_dir"
    fi
  done < <(find "$REPO_ROOT/apps/agent" -mindepth 2 -maxdepth 4 -type f -name go.mod -print 2>/dev/null | sort)

  # Compatibility for the original single-module layout during migration.
  if [[ -f "$REPO_ROOT/apps/agent/go.mod" ]]; then
    printf '%s\n' "$REPO_ROOT/apps/agent"
  fi
}

build_all() {
  local release_version build_id agent_dir relative agent_name agent_bin
  release_version="$(version)"
  validate_version "$release_version"
  build_id="${release_version//[^[:alnum:]._-]/-}-$(date -u +%Y%m%dT%H%M%SZ)-$$"
  BUILD_DIR="$RELEASE_ROOT/builds/$build_id"
  SERVER_BIN="$BUILD_DIR/server/vogo-server"
  require_command go
  require_command pnpm
  run_command "prepare release directories" mkdir -p "$BUILD_DIR/server" "$BUILD_DIR/web" "$BUILD_DIR/agents" "$BUILD_DIR/agents/config-examples"
  run_command "build frontend" pnpm --dir "$REPO_ROOT" --filter "$FRONTEND_PACKAGE" run build
  if ! "$DRY_RUN"; then
    [[ -d "$FRONTEND_DIST" ]] || die "frontend build did not create $FRONTEND_DIST"
    run_command "copy frontend artifact" cp -R "$FRONTEND_DIST/." "$BUILD_DIR/web/"
  else
    run_command "copy frontend artifact" cp -R "$FRONTEND_DIST/." "$BUILD_DIR/web/"
  fi
  run_command "build server" env CGO_ENABLED="${CGO_ENABLED:-0}" go -C "$SERVER_DIR" build -trimpath -ldflags "-s -w" -o "$SERVER_BIN" .

  while IFS= read -r agent_dir; do
    [[ -n "$agent_dir" ]] || continue
    relative="${agent_dir#"$REPO_ROOT"/}"
    agent_name="$(safe_name "$relative")"
    agent_bin="$BUILD_DIR/agents/vogo-agent-$agent_name"
    run_command "build agent: $agent_name" env CGO_ENABLED="${CGO_ENABLED:-0}" go -C "$agent_dir" build -trimpath -ldflags "-s -w -X main.version=$release_version" -o "$agent_bin" .
    if [[ -f "$agent_dir/manifest/config/config.example.yaml" ]] || "$DRY_RUN"; then
      run_command "copy agent config example: $agent_name" cp "$agent_dir/manifest/config/config.example.yaml" "$BUILD_DIR/agents/config-examples/$agent_name.yaml"
    fi
  done < <(discover_agent_modules)

  run_command "copy runtime configuration guide" cp "$REPO_ROOT/scripts/README.md" "$BUILD_DIR/RUNNING.md"
  run_command "write release metadata" bash -c 'printf "%s\n" "$1" > "$2"' _ "$release_version" "$BUILD_DIR/VERSION"
  run_command "activate release" ln -sfn "builds/$build_id" "$CURRENT_RELEASE"
  log "release directory: $BUILD_DIR"
}

package_all() {
  local release_id platform archive_name
  build_all
  release_id="$(basename "$BUILD_DIR")"
  platform="$(go env GOOS 2>/dev/null || uname -s | tr '[:upper:]' '[:lower:]')-$(go env GOARCH 2>/dev/null || uname -m)"
  archive_name="vogo-${release_id}-${platform}.tar.gz"
  run_command "prepare package directory" mkdir -p "$ARCHIVE_DIR"
  run_command "create package $archive_name" tar -C "$BUILD_DIR" -czf "$ARCHIVE_DIR/$archive_name" server/vogo-server web agents VERSION RUNNING.md
  log "package: $ARCHIVE_DIR/$archive_name"
}

pid_file() {
  printf '%s/%s.pid' "$PID_DIR" "$1"
}

is_running() {
  local component="$1" file pid marker command_line
  file="$(pid_file "$component")"
  [[ -r "$file" ]] || return 1
  IFS= read -r pid < "$file"
  [[ "$pid" =~ ^[0-9]+$ ]] || return 1
  kill -0 "$pid" 2>/dev/null || return 1
  case "$component" in
    server)
      marker="$SERVER_BIN"
      ;;
    frontend)
      marker="$BUILD_DIR/web"
      ;;
    agent:*)
      marker="$BUILD_DIR/agents/vogo-agent-${component#agent:}"
      ;;
    *)
      return 1
      ;;
  esac
  command_line="$(ps -p "$pid" -o command= 2>/dev/null || true)"
  [[ "$command_line" == *"$marker"* ]]
}

start_process() {
  local component="$1" working_dir="$2"
  shift 2
  local file log_file
  file="$(pid_file "$component")"
  log_file="$LOG_DIR/$component.log"
  if "$DRY_RUN"; then
    printf '[dry-run] start %s:' "$component"
    printf ' %q' "$@"
    printf ' > %q\n' "$log_file"
    return
  fi
  if is_running "$component"; then
    die "$component is already running (PID $(<"$file"))"
  fi
  (
    cd "$working_dir"
    nohup "$@" >>"$log_file" 2>&1 &
    printf '%s\n' "$!" > "$file"
  )
  sleep 0.2
  is_running "$component" || die "$component exited during startup; inspect $log_file"
  log "started $component (PID $(<"$file"), log $log_file)"
}

run_all() {
  local server_config frontend_port agent_config_dir agent_bin agent_base agent_config component file existing_component
  local -a agent_bins=()
  umask 077
  server_config="${VOGO_SERVER_CONFIG:-$RUNTIME_DIR/server-config}"
  frontend_port="${VOGO_FRONTEND_PORT:-4173}"
  agent_config_dir="${VOGO_AGENT_CONFIG_DIR:-$RUNTIME_DIR/agent-config}"
  if ! "$DRY_RUN"; then
    [[ -z "${VOGO_AGENT_BEARER_TOKEN:-}" ]] || die "VOGO_AGENT_BEARER_TOKEN is not accepted by the unified launcher; mount a per-Agent bearerTokenFile instead"
    require_command pnpm
    [[ -x "$SERVER_BIN" ]] || die "release is not built; run ./scripts/vogo.sh build first"
    [[ -d "$server_config" ]] || die "server config directory is missing: $server_config (provide mTLS paths through runtime configuration; secrets are not packaged)"
    [[ -d "$BUILD_DIR/web" ]] || die "frontend artifact is missing: $BUILD_DIR/web"
    mkdir -p "$PID_DIR" "$LOG_DIR"
    while IFS= read -r agent_bin; do
      [[ -f "$agent_bin" ]] || continue
      agent_bins+=("$agent_bin")
      agent_base="$(basename "$agent_bin")"
      agent_config="$agent_config_dir/${agent_base#vogo-agent-}.yaml"
      [[ -r "$agent_config" ]] || die "Agent config is missing: $agent_config (tokens and mTLS keys must be mounted at runtime)"
      if ! "$agent_bin" -health-check -config "$agent_config" >/dev/null; then
        die "Agent runtime configuration or credential check failed: $agent_config"
      fi
    done < <(find "$BUILD_DIR/agents" -maxdepth 1 -type f -name 'vogo-agent-*' -print 2>/dev/null | sort)
    ((${#agent_bins[@]} > 0)) || die "release contains no Agent binaries: $BUILD_DIR/agents"
    while IFS= read -r file; do
      [[ -n "$file" ]] || continue
      existing_component="$(basename "$file" .pid)"
      is_running "$existing_component" && die "$existing_component is already running; use status or stop first"
    done < <(component_pid_files)
    ROLLBACK_STARTUP=true
    trap rollback_startup EXIT
  fi

  start_process server "$REPO_ROOT" env GF_GCFG_PATH="$server_config" "$SERVER_BIN"
  start_process frontend "$REPO_ROOT" pnpm --dir "$REPO_ROOT/apps/web-antd-vogo" exec vite preview --host 127.0.0.1 --port "$frontend_port" --outDir "$BUILD_DIR/web"

  if "$DRY_RUN" && [[ ! -d "$BUILD_DIR/agents" ]]; then
    start_process "agent:task" "$REPO_ROOT" "$BUILD_DIR/agents/vogo-agent-task" -config "$agent_config_dir/task.yaml"
    return
  fi
  if ! "$DRY_RUN"; then
    for agent_bin in "${agent_bins[@]}"; do
      agent_base="$(basename "$agent_bin")"
      agent_config="$agent_config_dir/${agent_base#vogo-agent-}.yaml"
      component="agent:${agent_base#vogo-agent-}"
      start_process "$component" "$REPO_ROOT" "$agent_bin" -config "$agent_config"
    done
    ROLLBACK_STARTUP=false
    trap - EXIT
    return
  fi
  while IFS= read -r agent_bin; do
    [[ -f "$agent_bin" ]] || continue
    agent_base="$(basename "$agent_bin")"
    agent_config="$agent_config_dir/${agent_base#vogo-agent-}.yaml"
    component="agent:${agent_base#vogo-agent-}"
    start_process "$component" "$REPO_ROOT" "$agent_bin" -config "$agent_config"
  done < <(find "$BUILD_DIR/agents" -maxdepth 1 -type f -name 'vogo-agent-*' -print 2>/dev/null | sort)
}

component_pid_files() {
  local agent_bin agent_base
  local found_agent=false
  if "$DRY_RUN"; then
    printf '%s\n' "$PID_DIR/server.pid" "$PID_DIR/frontend.pid"
    if [[ -d "$BUILD_DIR/agents" ]]; then
      while IFS= read -r agent_bin; do
        found_agent=true
        agent_base="$(basename "$agent_bin")"
        printf '%s/agent:%s.pid\n' "$PID_DIR" "${agent_base#vogo-agent-}"
      done < <(find "$BUILD_DIR/agents" -maxdepth 1 -type f -name 'vogo-agent-*' -print 2>/dev/null | sort)
    fi
    if ! "$found_agent"; then
      printf '%s\n' "$PID_DIR/agent:task.pid"
    fi
    return
  fi
  find "$PID_DIR" -maxdepth 1 -type f -name '*.pid' -print 2>/dev/null | sort
}

status_all() {
  local file component pid found=false
  while IFS= read -r file; do
    [[ -n "$file" ]] || continue
    found=true
    component="$(basename "$file" .pid)"
    if "$DRY_RUN"; then
      printf '[dry-run] status %s\n' "$component"
      continue
    fi
    IFS= read -r pid < "$file" || pid=""
    if is_running "$component"; then
      printf '%-24s running (PID %s)\n' "$component" "$pid"
    else
      printf '%-24s stopped (stale PID file)\n' "$component"
    fi
  done < <(component_pid_files)
  "$found" || log "no managed processes"
}

stop_all() {
  local file component pid deadline
  while IFS= read -r file; do
    [[ -n "$file" ]] || continue
    component="$(basename "$file" .pid)"
    if "$DRY_RUN"; then
      printf '[dry-run] stop %s\n' "$component"
      continue
    fi
    IFS= read -r pid < "$file" || pid=""
    if [[ "$pid" =~ ^[0-9]+$ ]] && kill -0 "$pid" 2>/dev/null; then
      if ! is_running "$component"; then
        log "$component PID $pid no longer belongs to this release; removing stale PID file without sending a signal"
        rm -f -- "$file"
        continue
      fi
      kill -TERM "$pid"
      deadline=$((SECONDS + 30))
      while kill -0 "$pid" 2>/dev/null && ((SECONDS < deadline)); do
        sleep 1
      done
      if kill -0 "$pid" 2>/dev/null; then
        log "$component did not stop within 30 seconds; leaving it running"
        continue
      fi
    fi
    rm -f -- "$file"
    log "stopped $component"
  done < <(component_pid_files)
}

if [[ "${1:-}" == "--dry-run" ]]; then
  DRY_RUN=true
  shift
fi

case "${1:-}" in
  build)
    build_all
    ;;
  package)
    package_all
    ;;
  run)
    run_all
    ;;
  stop)
    stop_all
    ;;
  status)
    status_all
    ;;
  help|-h|--help|"")
    usage
    ;;
  *)
    usage >&2
    die "unsupported command: $1"
    ;;
esac
