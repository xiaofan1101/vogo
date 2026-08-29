#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." && pwd)"
RELEASE_ROOT="${VOGO_RELEASE_DIR:-$REPO_ROOT/dist/vogo}"
CURRENT_RELEASE="$RELEASE_ROOT/current"
BUILD_DIR="$CURRENT_RELEASE"
ARCHIVE_DIR="$RELEASE_ROOT/packages"
RUNTIME_DIR="${VOGO_RUNTIME_DIR:-$REPO_ROOT/.vogo/runtime}"
PID_DIR="$RUNTIME_DIR/pids"
LOG_DIR="$RUNTIME_DIR/logs"
AGENT_RUN_DIR="${VOGO_AGENT_RUN_DIR:-$RUNTIME_DIR/agents}"
FRONTEND_PACKAGE="@vben/web-antd-vogo"
FRONTEND_DIST="$REPO_ROOT/apps/web-antd-vogo/dist"
SERVER_DIR="$REPO_ROOT/apps/server"
SERVER_BIN="$BUILD_DIR/server/vogo-server"
DRY_RUN=false
ROLLBACK_STARTUP=false

usage() {
  cat <<'EOF'
Usage: ./scripts/vogo/vogo.sh [--dry-run] [command]

Commands:
  (none)      Start the development Server, frontend, and every runnable Agent.
  build       Build one Server+frontend binary and every Agent executable.
  package     Run build and create dist/vogo/packages/vogo-<platform>.tar.gz.
  run         Explicit alias for the default development start behavior.
  stop        Stop all processes started by this script.
  status      Show the managed process status.

Options:
  --dry-run   Print resolved actions without building, starting, or stopping anything.

Environment:
  VOGO_RELEASE_DIR       Build/package root (default: dist/vogo).
  VOGO_RUNTIME_DIR       PID/log root (default: .vogo/runtime).
  VOGO_AGENT_RUN_DIR     Runnable environment-specific Agents (default: .vogo/runtime/agents).
  VOGO_SERVER_CONFIG     Development Server config (default: apps/server/manifest/config).
  VOGO_AGENT_TEMPLATE_DIR Optional prebuilt Agent template directory used by Server downloads.
  VOGO_AGENT_BASE_CONFIG Immutable Agent base YAML packed at release build time.
  VOGO_AGENT_SERVER_CA   Public Server root CA certificate packed into Agents.
  VOGO_AGENT_TARGETS     Space-separated GOOS/GOARCH template targets.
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

discover_runnable_agents() {
  local agent_binary
  [[ -d "$AGENT_RUN_DIR" ]] || return 0
  while IFS= read -r agent_binary; do
    [[ -x "$agent_binary" ]] && printf '%s\n' "$agent_binary"
  done < <(find "$AGENT_RUN_DIR" -maxdepth 1 -type f -name 'vogo-agent-*' -print 2>/dev/null | sort)
}

agent_component_name() {
  printf 'agent-%s' "$(basename "$1")"
}

build_agent_templates() {
  local release_version="$1" agent_dir="$2" agent_type base_config server_ca targets
  agent_type="$(basename "$agent_dir")"
  base_config="${VOGO_AGENT_BASE_CONFIG:-}"
  server_ca="${VOGO_AGENT_SERVER_CA:-}"
  targets="${VOGO_AGENT_TARGETS:-linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64}"
  if "$DRY_RUN"; then
    run_command "pack immutable Agent resources: $agent_type" gf pack "<staging>/manifest,<staging>/resource" "$agent_dir/internal/packed/zz_build_pack_data.go" -n=packed
    local target target_os target_arch suffix
    for target in $targets; do
      target_os="${target%/*}"
      target_arch="${target#*/}"
      suffix=""
      [[ "$target_os" == "windows" ]] && suffix=".exe"
      run_command "build Agent template: $agent_type $target_os/$target_arch" env CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go -C "$agent_dir" build -trimpath -ldflags "-s -w -X main.version=$release_version" -o "$BUILD_DIR/agents/vogo-agent-$agent_type-$target_os-$target_arch$suffix" .
    done
    return
  fi
  [[ -n "$base_config" && -r "$base_config" ]] || die "VOGO_AGENT_BASE_CONFIG must point to the immutable shared SaaS Agent configuration"
  [[ -n "$server_ca" && -r "$server_ca" ]] || die "VOGO_AGENT_SERVER_CA must point to the public Server root CA certificate"
  (
    local stage packed_file target target_os target_arch suffix
    stage="$(mktemp -d)"
    packed_file="$agent_dir/internal/packed/zz_build_pack_data.go"
    cleanup_pack() {
      rm -f -- "$packed_file"
      rm -rf -- "$stage"
    }
    trap cleanup_pack EXIT
    mkdir -p "$stage/manifest/config" "$stage/resource/certs"
    cp "$base_config" "$stage/manifest/config/config.yaml"
    cp "$server_ca" "$stage/resource/certs/server-ca.crt"
    gf pack "$stage/manifest,$stage/resource" "$packed_file" -n=packed >/dev/null
    for target in $targets; do
      [[ "$target" == */* ]] || die "invalid VOGO_AGENT_TARGETS entry: $target"
      target_os="${target%/*}"
      target_arch="${target#*/}"
      case "$target_os/$target_arch" in
        linux/amd64|linux/arm64|windows/amd64|windows/arm64|darwin/amd64|darwin/arm64) ;;
        *) die "unsupported Agent target: $target" ;;
      esac
      suffix=""
      [[ "$target_os" == "windows" ]] && suffix=".exe"
      run_command "build Agent template: $agent_type $target_os/$target_arch" env CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go -C "$agent_dir" build -trimpath -ldflags "-s -w -X main.version=$release_version" -o "$BUILD_DIR/agents/vogo-agent-$agent_type-$target_os-$target_arch$suffix" .
    done
  )
}

build_server_with_frontend() {
  local stage packed_file
  packed_file="$SERVER_DIR/internal/packed/zz_build_pack_data.go"
  if "$DRY_RUN"; then
    run_command "stage frontend for GoFrame resources" cp -R "$FRONTEND_DIST/." "<staging>/resource/public/admin/"
    run_command "pack frontend into Server with GoFrame" gf pack "<staging>/resource" "$packed_file" -n=packed
    run_command "verify embedded frontend" env VOGO_VERIFY_PACKED_FRONTEND=1 go -C "$SERVER_DIR" test ./internal/packed -run TestEmbeddedAdminFrontend -count=1
    run_command "build Server with embedded frontend" env CGO_ENABLED="${CGO_ENABLED:-0}" go -C "$SERVER_DIR" build -trimpath -ldflags "-s -w" -o "$SERVER_BIN" .
    return
  fi
  [[ -f "$FRONTEND_DIST/index.html" ]] || die "frontend build did not create $FRONTEND_DIST/index.html"
  (
    stage="$(mktemp -d)"
    cleanup_pack() {
      rm -f -- "$packed_file"
      rm -rf -- "$stage"
    }
    trap cleanup_pack EXIT
    mkdir -p "$stage/resource/public/admin"
    cp -R "$SERVER_DIR/resource/." "$stage/resource/"
    cp -R "$FRONTEND_DIST/." "$stage/resource/public/admin/"
    run_command "pack frontend into Server with GoFrame" gf pack "$stage/resource" "$packed_file" -n=packed
    run_command "verify embedded frontend" env VOGO_VERIFY_PACKED_FRONTEND=1 go -C "$SERVER_DIR" test ./internal/packed -run TestEmbeddedAdminFrontend -count=1
    run_command "build Server with embedded frontend" env CGO_ENABLED="${CGO_ENABLED:-0}" go -C "$SERVER_DIR" build -trimpath -ldflags "-s -w" -o "$SERVER_BIN" .
  )
}

build_all() {
  local release_version build_id agent_dir
  release_version="$(version)"
  validate_version "$release_version"
  build_id="${release_version//[^[:alnum:]._-]/-}-$(date -u +%Y%m%dT%H%M%SZ)-$$"
  BUILD_DIR="$RELEASE_ROOT/builds/$build_id"
  SERVER_BIN="$BUILD_DIR/server/vogo-server"
  require_command go
  require_command pnpm
  require_command gf
  run_command "prepare release directories" mkdir -p "$BUILD_DIR/server" "$BUILD_DIR/agents"
  run_command "build frontend" pnpm --dir "$REPO_ROOT" --filter "$FRONTEND_PACKAGE" run build
  build_server_with_frontend

  while IFS= read -r agent_dir; do
    [[ -n "$agent_dir" ]] || continue
    build_agent_templates "$release_version" "$agent_dir"
  done < <(discover_agent_modules)

  run_command "copy runtime configuration guide" cp "$REPO_ROOT/scripts/vogo/README.md" "$BUILD_DIR/RUNNING.md"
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
  run_command "create package $archive_name" tar -C "$BUILD_DIR" -czf "$ARCHIVE_DIR/$archive_name" server/vogo-server agents VERSION RUNNING.md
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
      marker="$SERVER_DIR/main.go"
      ;;
    frontend)
      marker="$REPO_ROOT"
      ;;
    agent-*)
      marker="$AGENT_RUN_DIR/${component#agent-}"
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
  local server_config agent_template_dir file existing_component agent_binary agent_component agent_count=0
  umask 077
  server_config="${VOGO_SERVER_CONFIG:-$SERVER_DIR/manifest/config}"
  agent_template_dir="${VOGO_AGENT_TEMPLATE_DIR:-$CURRENT_RELEASE/agents}"
  if ! "$DRY_RUN"; then
    [[ -z "${VOGO_AGENT_BEARER_TOKEN:-}" ]] || die "VOGO_AGENT_BEARER_TOKEN is not accepted by the unified launcher; Agent credentials are generated on the target machine"
    [[ -d "$server_config" ]] || die "server config directory is missing: $server_config (provide mTLS paths through runtime configuration; secrets are not packaged)"
    require_command gf
    require_command pnpm
  fi
  if ! "$DRY_RUN"; then
    mkdir -p "$PID_DIR" "$LOG_DIR" "$AGENT_RUN_DIR"
    while IFS= read -r file; do
      [[ -n "$file" ]] || continue
      existing_component="$(basename "$file" .pid)"
      is_running "$existing_component" && die "$existing_component is already running; use status or stop first"
    done < <(component_pid_files)
    ROLLBACK_STARTUP=true
    trap rollback_startup EXIT
  fi

  start_process server "$SERVER_DIR" env GF_GCFG_PATH="$server_config" VOGO_AGENT_TEMPLATE_DIR="$agent_template_dir" gf run "$SERVER_DIR/main.go"
  start_process frontend "$REPO_ROOT" pnpm --dir "$REPO_ROOT" dev:antd-vogo
  while IFS= read -r agent_binary; do
    [[ -n "$agent_binary" ]] || continue
    agent_component="$(agent_component_name "$agent_binary")"
    start_process "$agent_component" "$(dirname "$agent_binary")" "$agent_binary"
    agent_count=$((agent_count + 1))
  done < <(discover_runnable_agents)
  if ((agent_count == 0)); then
    log "no runnable Agents found in $AGENT_RUN_DIR; Server and frontend remain running"
  fi
  if ! "$DRY_RUN"; then
    ROLLBACK_STARTUP=false
    trap - EXIT
    return
  fi
}

component_pid_files() {
  if "$DRY_RUN"; then
    local agent_binary
    while IFS= read -r agent_binary; do
      [[ -n "$agent_binary" ]] || continue
      printf '%s/%s.pid\n' "$PID_DIR" "$(agent_component_name "$agent_binary")"
    done < <(discover_runnable_agents)
    printf '%s\n' "$PID_DIR/frontend.pid"
    printf '%s\n' "$PID_DIR/server.pid"
    return
  fi
  [[ -d "$PID_DIR" ]] || return 0
  find "$PID_DIR" -maxdepth 1 -type f \( -name 'agent-*.pid' -o -name 'frontend.pid' -o -name 'server.pid' \) -print 2>/dev/null | sort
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
  run|"")
    run_all
    ;;
  stop)
    stop_all
    ;;
  status)
    status_all
    ;;
  help|-h|--help)
    usage
    ;;
  *)
    usage >&2
    die "unsupported command: $1"
    ;;
esac
