#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." && pwd)"
RELEASE_ROOT="${VOGO_RELEASE_DIR:-$REPO_ROOT/dist/vogo}"
CURRENT_RELEASE="$RELEASE_ROOT/current"
BUILD_DIR="$CURRENT_RELEASE"
ARCHIVE_DIR="$RELEASE_ROOT/packages"
DEV_ROOT="${VOGO_DEV_DIR:-$REPO_ROOT/.dev}"
DEV_SERVER_DIR="$DEV_ROOT/server"
DEV_SERVER_BIN="$DEV_SERVER_DIR/vogo-server"
DEV_AGENT_TEMPLATE_DIR="$DEV_ROOT/templates"
DEV_AGENT_RUN_DIR="$DEV_ROOT/agents"
DEV_TOOL_DIR="$DEV_ROOT/tools"
DEV_PKI_DIR="${VOGO_DEV_PKI_DIR:-$DEV_ROOT/pki}"
RUNTIME_DIR="${VOGO_RUNTIME_DIR:-$DEV_ROOT/runtime}"
PID_DIR="$RUNTIME_DIR/pids"
LOG_DIR="$RUNTIME_DIR/logs"
AGENT_RUN_DIR="${VOGO_AGENT_RUN_DIR:-$DEV_AGENT_RUN_DIR}"
# Release Agent templates use the fixed data directory /data/vogo/agent; development builds omit this
# marker and keep their data in vogo/agent below the run directory (.dev/agents/vogo/agent).
AGENT_RELEASE_LDFLAGS="-X vogo-task-agent/internal/config.buildMode=release"
FRONTEND_PACKAGE="@vben/web-antd-vogo"
FRONTEND_DIST="$REPO_ROOT/apps/web-antd-vogo/dist"
PORTAL_PACKAGE="@vben/portal"
PORTAL_DIST="$REPO_ROOT/apps/portal/dist"
SERVER_DIR="$REPO_ROOT/apps/server"
SERVER_DEPLOY_DIR="${VOGO_SERVER_DEPLOY_DIR:-$SERVER_DIR/deploy}"
SERVER_RELEASE_TARGET="${VOGO_SERVER_TARGET:-linux/amd64}"
DEPLOY_ENV=""
DEPLOY_CONFIG=""
SERVER_BIN="$BUILD_DIR/server/vogo-server"
DRY_RUN=false
ROLLBACK_STARTUP=false
DEVELOPMENT_BUILD_STAGE=""

usage() {
  cat <<'EOF'
Usage: ./scripts/vogo/vogo.sh [--dry-run] [command]

Commands:
  (none)      Rebuild Server+admin+portal and every Agent, then restart managed services.
  server <env>
              Build only the Server+admin+portal binary into dist/vogo/server/<env>/vogo-server.
              This is what `make build ENV=<env>` in apps/server runs.
  build <env> Build one Server+admin+portal binary and every Agent executable. Only
              apps/server/deploy/config.<env>.yaml is packed into the Server binary as its config.
  package <env>
              Run build <env> and create dist/vogo/packages/vogo-<env>-...-<platform>.tar.gz.
  run         Explicit alias for the default .dev rebuild-and-restart behavior.
  stop        Stop all processes started by this script.
  status      Show the managed process status.

Options:
  --dry-run   Print resolved actions without building, starting, or stopping anything.

Environment:
  VOGO_DEV_DIR           Local build/runtime root (default: .dev).
  VOGO_DEV_PKI_DIR       Local Agent PKI directory (default: .dev/pki).
  VOGO_DEV_SKIP_BUILD    Reuse existing .dev executables but still restart services (default: false).
  VOGO_DEV_SKIP_HEALTHCHECK Skip the local Server health wait (default: false).
  VOGO_DEV_SERVER_HEALTH_URL Local Server health URL (default: http://127.0.0.1:8888/api/v1/health).
  VOGO_DEV_AGENT_TENANT_ID Agent bootstrap tenant (default: default).
  VOGO_DEV_AGENT_ENVIRONMENT Agent bootstrap environment code (default: default).
  VOGO_RELEASE_DIR       Build/package root (default: dist/vogo).
  VOGO_RUNTIME_DIR       PID/log root (default: .dev/runtime).
  VOGO_AGENT_RUN_DIR     Runnable development Agents (default: .dev/agents).
  VOGO_SERVER_CONFIG     Local Server config directory with config.yaml (default: apps/server/manifest/config).
  VOGO_SERVER_DEPLOY_DIR Directory of per-environment Server configs config.<env>.yaml (default: apps/server/deploy).
  VOGO_SERVER_TARGET     GOOS/GOARCH of release Server binaries (default: linux/amd64).
  VOGO_AGENT_TEMPLATE_DIR Agent template directory written into the local Server config (default: .dev/templates).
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
  local exit_status=$?
  if "$ROLLBACK_STARTUP"; then
    log "startup did not complete; stopping components started by this invocation"
    stop_all || true
  fi
  [[ -z "$DEVELOPMENT_BUILD_STAGE" ]] || rm -rf -- "$DEVELOPMENT_BUILD_STAGE"
  return "$exit_status"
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
    run_command "pack immutable Agent resources: $agent_type" gf pack "<staging>/manifest,<staging>/resource" "<staging>/zz_build_pack_data.go" -n=packed
    run_command "install generated Agent resources: $agent_type" mv -f "<staging>/zz_build_pack_data.go" "$agent_dir/internal/packed/zz_build_pack_data.go"
    local target target_os target_arch suffix
    for target in $targets; do
      target_os="${target%/*}"
      target_arch="${target#*/}"
      suffix=""
      [[ "$target_os" == "windows" ]] && suffix=".exe"
      run_command "build Agent template: $agent_type $target_os/$target_arch" env CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go -C "$agent_dir" build -trimpath -ldflags "-s -w -X main.version=$release_version $AGENT_RELEASE_LDFLAGS" -o "$BUILD_DIR/agents/vogo-agent-$agent_type-$target_os-$target_arch$suffix" .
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
    gf pack "$stage/manifest,$stage/resource" "$stage/zz_build_pack_data.go" -n=packed >/dev/null
    mv -f -- "$stage/zz_build_pack_data.go" "$packed_file"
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
      run_command "build Agent template: $agent_type $target_os/$target_arch" env CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go -C "$agent_dir" build -trimpath -ldflags "-s -w -X main.version=$release_version $AGENT_RELEASE_LDFLAGS" -o "$BUILD_DIR/agents/vogo-agent-$agent_type-$target_os-$target_arch$suffix" .
    done
  )
}

# run_in_server_dir runs a command from apps/server, where gf build finds main.go and hack/config.yaml.
run_in_server_dir() {
  (cd "$SERVER_DIR" && "$@")
}

# build_server_with_frontend packs the frontends, and for a release the chosen environment's config
# (argument 2) as manifest/config/config.yaml, into the Server binary, then compiles it with gf build for
# the GOOS/GOARCH in argument 3. gf build stamps the version (-v), commit and UTC build time that
# internal/library/buildinfo reads. Development builds pass no config: the local launcher points the
# Server at its config directory instead. hack/config.yaml has no packSrc, so gf build packs nothing
# else (it would otherwise pack the whole manifest, local development config included).
build_server_with_frontend() {
  local description="$1" config_file="$2" target="$3" stage packed_file pack_sources release_version
  packed_file="$SERVER_DIR/internal/packed/zz_build_pack_data.go"
  release_version="$(version)"
  validate_version "$release_version"
  if "$DRY_RUN"; then
    run_command "stage frontend for GoFrame resources" cp -R "$FRONTEND_DIST/." "<staging>/resource/public/admin/"
    run_command "stage portal for GoFrame resources" cp -R "$PORTAL_DIST/." "<staging>/resource/public/portal/"
    pack_sources="<staging>/resource"
    if [[ -n "$config_file" ]]; then
      run_command "stage Server config: $DEPLOY_ENV" cp "$config_file" "<staging>/manifest/config/config.yaml"
      pack_sources="<staging>/manifest,<staging>/resource"
    fi
    run_command "pack frontend into Server with GoFrame" gf pack "$pack_sources" "<staging>/zz_build_pack_data.go" -n=packed
    run_command "install generated Server resources" mv -f "<staging>/zz_build_pack_data.go" "$packed_file"
    run_command "verify embedded frontend" env VOGO_VERIFY_PACKED_FRONTEND=1 go -C "$SERVER_DIR" test ./internal/packed -run TestEmbeddedProductFrontends -count=1
    [[ -z "$config_file" ]] || run_command "verify embedded Server config" env VOGO_VERIFY_PACKED_CONFIG="$config_file" go -C "$SERVER_DIR" test ./internal/packed -run TestEmbeddedServerConfig -count=1
    run_command "$description" run_in_server_dir env TZ=UTC gf build main.go -ew -s "${target%/*}" -a "${target#*/}" -v "$release_version" --extra=-trimpath -o "$SERVER_BIN"
    return
  fi
  [[ -f "$FRONTEND_DIST/index.html" ]] || die "frontend build did not create $FRONTEND_DIST/index.html"
  [[ -f "$PORTAL_DIST/index.html" ]] || die "portal build did not create $PORTAL_DIST/index.html"
  (
    stage="$(mktemp -d)"
    cleanup_pack() {
      rm -f -- "$packed_file"
      rm -rf -- "$stage"
    }
    trap cleanup_pack EXIT
    cp -R "$SERVER_DIR/resource/." "$stage/resource/"
    # Replace only this build's staging directories, so checked-in placeholders
    # or locally copied resources cannot leak into the product artifacts.
    rm -rf -- "$stage/resource/public/admin" "$stage/resource/public/portal"
    mkdir -p "$stage/resource/public/admin" "$stage/resource/public/portal"
    cp -R "$FRONTEND_DIST/." "$stage/resource/public/admin/"
    cp -R "$PORTAL_DIST/." "$stage/resource/public/portal/"
    pack_sources="$stage/resource"
    if [[ -n "$config_file" ]]; then
      mkdir -p "$stage/manifest/config"
      run_command "stage Server config: $DEPLOY_ENV" cp "$config_file" "$stage/manifest/config/config.yaml"
      pack_sources="$stage/manifest,$stage/resource"
    fi
    run_command "pack frontend into Server with GoFrame" gf pack "$pack_sources" "$stage/zz_build_pack_data.go" -n=packed
    run_command "install generated Server resources" mv -f "$stage/zz_build_pack_data.go" "$packed_file"
    run_command "verify embedded frontend" env VOGO_VERIFY_PACKED_FRONTEND=1 go -C "$SERVER_DIR" test ./internal/packed -run TestEmbeddedProductFrontends -count=1
    [[ -z "$config_file" ]] || run_command "verify embedded Server config" env VOGO_VERIFY_PACKED_CONFIG="$config_file" go -C "$SERVER_DIR" test ./internal/packed -run TestEmbeddedServerConfig -count=1
    run_command "$description" run_in_server_dir env TZ=UTC gf build main.go -ew -s "${target%/*}" -a "${target#*/}" -v "$release_version" --extra=-trimpath -o "$SERVER_BIN"
  )
}

# select_deploy_environment picks the Server config packed by build/package: config.<env>.yaml in
# SERVER_DEPLOY_DIR. Only that one file goes into the binary; other environments' configs never do.
select_deploy_environment() {
  local name="${1:-}"
  [[ -n "$name" ]] || die "missing environment name: use 'build <env>' or 'package <env>' to pack $SERVER_DEPLOY_DIR/config.<env>.yaml"
  [[ "$name" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] || die "invalid environment name: $name (use letters, digits, '.', '_' and '-')"
  DEPLOY_ENV="$name"
  DEPLOY_CONFIG="$SERVER_DEPLOY_DIR/config.$name.yaml"
  [[ -f "$DEPLOY_CONFIG" && -r "$DEPLOY_CONFIG" ]] || die "Server config for environment $name is missing: $DEPLOY_CONFIG"
}

# write_development_server_config copies the local config and points its Agent gateway at the
# development PKI and templates, so the launcher passes no settings through environment variables.
write_development_server_config() {
  local source="$1" target="$2" template_dir="$3" cert="$DEV_PKI_DIR/server-fullchain.crt" key="$DEV_PKI_DIR/server.key"
  case "$template_dir$cert$key" in
    *"'"*) die "development paths must not contain single quotes: $template_dir $cert $key" ;;
  esac
  if "$DRY_RUN"; then
    printf '[dry-run] write development Server config: %s from %s (agentManager on 127.0.0.1:8443, certFile %s, keyFile %s, templateDir %s)\n' "$target" "$source" "$cert" "$key" "$template_dir"
    return
  fi
  [[ -f "$source" ]] || die "server config file is missing: $source"
  mkdir -p "$(dirname "$target")"
  awk -v q="'" -v cert="$cert" -v key="$key" -v template_dir="$template_dir" '
    /^[A-Za-z_][A-Za-z0-9_]*:/ { top = $1; second = "" }
    /^  [A-Za-z_][A-Za-z0-9_]*:/ { second = $1 }
    top == "agentManager:" && /^  enabled:/ { print "  enabled: true"; replaced++; next }
    top == "agentManager:" && /^  address:/ { print "  address: " q "127.0.0.1:8443" q; replaced++; next }
    top == "agentManager:" && second == "tls:" && /^    certFile:/ { print "    certFile: " q cert q; replaced++; next }
    top == "agentManager:" && second == "tls:" && /^    keyFile:/ { print "    keyFile: " q key q; replaced++; next }
    top == "agentManager:" && second == "packaging:" && /^    templateDir:/ { print "    templateDir: " q template_dir q; replaced++; next }
    { print }
    END { if (replaced != 5) exit 3 }
  ' "$source" > "$target.tmp" || {
    rm -f -- "$target.tmp"
    die "cannot write the development Server config: $source must define agentManager.enabled, address, tls.certFile, tls.keyFile and packaging.templateDir"
  }
  mv -f -- "$target.tmp" "$target"
}

is_truthy() {
  case "${1:-}" in
    1|true|TRUE|yes|YES|on|ON) return 0 ;;
    *) return 1 ;;
  esac
}

development_pki_complete() {
  local directory="$1" name
  for name in server-ca.crt server-fullchain.crt server.key agent-client-ca.crt agent-client-ca.key; do
    [[ -s "$directory/$name" ]] || return 1
  done
}

prepare_development_pki() {
  local name found=false
  if development_pki_complete "$DEV_PKI_DIR"; then
    log "reuse development Agent PKI: $DEV_PKI_DIR"
    return
  fi
  if "$DRY_RUN"; then
    run_command "generate development Agent PKI" "$REPO_ROOT/scripts/vogo/generate-agent-pki.sh" --out-dir "$DEV_PKI_DIR"
    return
  fi
  for name in server-ca.crt server-fullchain.crt server.key agent-client-ca.crt agent-client-ca.key; do
    [[ ! -e "$DEV_PKI_DIR/$name" ]] || found=true
  done
  "$found" && die "development PKI is incomplete in $DEV_PKI_DIR; repair it or set VOGO_DEV_PKI_DIR to a complete PKI directory"
  require_command openssl
  run_command "generate development Agent PKI" "$REPO_ROOT/scripts/vogo/generate-agent-pki.sh" --out-dir "$DEV_PKI_DIR"
}

discover_development_agent_binaries() {
  local agent_dir
  while IFS= read -r agent_dir; do
    [[ -n "$agent_dir" ]] || continue
    printf '%s/vogo-agent-%s\n' "$AGENT_RUN_DIR" "$(basename "$agent_dir")"
  done < <(discover_agent_modules)
}

development_agent_binaries() {
  discover_development_agent_binaries
}

validate_development_executables() {
  local agent_binary agent_count=0
  [[ "$DRY_RUN" == true || -x "$DEV_SERVER_BIN" ]] || die "development Server is missing or not executable: $DEV_SERVER_BIN"
  while IFS= read -r agent_binary; do
    [[ -n "$agent_binary" ]] || continue
    agent_count=$((agent_count + 1))
    [[ "$DRY_RUN" == true || -x "$agent_binary" ]] || die "development Agent is missing or not executable: $agent_binary"
  done < <(development_agent_binaries)
  ((agent_count > 0)) || die "no executable Agent modules were found under apps/agent"
}

build_development_agent() {
  local release_version="$1" agent_dir="$2" target_os="$3" target_arch="$4"
  local agent_type config_source packed_file template_path output_path
  agent_type="$(basename "$agent_dir")"
  config_source="$REPO_ROOT/scripts/vogo/config/agent-$agent_type.dev.yaml"
  packed_file="$agent_dir/internal/packed/zz_build_pack_data.go"
  template_path="$DEV_AGENT_TEMPLATE_DIR/vogo-agent-$agent_type-$target_os-$target_arch"
  output_path="$AGENT_RUN_DIR/vogo-agent-$agent_type"
  if "$DRY_RUN"; then
    run_command "pack development Agent resources: $agent_type" gf pack "<staging>/manifest,<staging>/resource" "<staging>/zz_build_pack_data.go" -n=packed
    run_command "install generated Agent resources: $agent_type" mv -f "<staging>/zz_build_pack_data.go" "$packed_file"
    run_command "build development Agent template: $agent_type $target_os/$target_arch" env CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go -C "$agent_dir" build -trimpath -ldflags "-s -w -X main.version=$release_version" -o "$template_path" .
    run_command "append development Agent bootstrap: $agent_type" "$DEV_TOOL_DIR/vogo-agent-pack" -input "$template_path" -output "$output_path" -tenant "${VOGO_DEV_AGENT_TENANT_ID:-default}" -environment "${VOGO_DEV_AGENT_ENVIRONMENT:-default}"
    run_command "verify development Agent: $agent_type" "$output_path" -health-check
    return
  fi
  [[ -r "$config_source" ]] || die "development Agent configuration is missing: $config_source"
  (
    local stage
    stage="$(mktemp -d)"
    cleanup_development_agent_pack() {
      rm -f -- "$packed_file"
      rm -rf -- "$stage"
    }
    trap cleanup_development_agent_pack EXIT
    mkdir -p "$stage/manifest/config" "$stage/resource/certs"
    cp "$config_source" "$stage/manifest/config/config.yaml"
    cp "$DEV_PKI_DIR/server-ca.crt" "$stage/resource/certs/server-ca.crt"
    run_command "pack development Agent resources: $agent_type" gf pack "$stage/manifest,$stage/resource" "$stage/zz_build_pack_data.go" -n=packed
    run_command "install generated Agent resources: $agent_type" mv -f "$stage/zz_build_pack_data.go" "$packed_file"
    run_command "build development Agent template: $agent_type $target_os/$target_arch" env CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go -C "$agent_dir" build -trimpath -ldflags "-s -w -X main.version=$release_version" -o "$template_path" .
    run_command "append development Agent bootstrap: $agent_type" "$DEV_TOOL_DIR/vogo-agent-pack" -input "$template_path" -output "$output_path" -tenant "${VOGO_DEV_AGENT_TENANT_ID:-default}" -environment "${VOGO_DEV_AGENT_ENVIRONMENT:-default}"
    (
      cd "$AGENT_RUN_DIR"
      run_command "verify development Agent: $agent_type" "$output_path" -health-check
    )
  )
}

build_development_all() {
  local release_version target_os target_arch agent_dir agent_count=0
  release_version="$(version)"
  validate_version "$release_version"
  target_os="$(go env GOOS)"
  target_arch="$(go env GOARCH)"
  case "$target_os/$target_arch" in
    linux/amd64|linux/arm64|windows/amd64|windows/arm64|darwin/amd64|darwin/arm64) ;;
    *) die "unsupported development Agent target: $target_os/$target_arch" ;;
  esac
  BUILD_DIR="$DEV_ROOT"
  SERVER_BIN="$DEV_SERVER_BIN"
  run_command "prepare development directories" mkdir -p "$DEV_SERVER_DIR" "$DEV_AGENT_TEMPLATE_DIR" "$AGENT_RUN_DIR" "$DEV_TOOL_DIR" "$PID_DIR" "$LOG_DIR"
  prepare_development_pki
  run_command "build development frontend" pnpm --dir "$REPO_ROOT" --filter "$FRONTEND_PACKAGE" run build
  run_command "build development portal" pnpm --dir "$REPO_ROOT" --filter "$PORTAL_PACKAGE" run build
  build_server_with_frontend "build development Server with embedded frontend" "" "$target_os/$target_arch"
  run_command "build Agent bootstrap tool" go -C "$REPO_ROOT/apps/agent/bundle" build -trimpath -o "$DEV_TOOL_DIR/vogo-agent-pack" ./cmd/vogo-agent-pack
  while IFS= read -r agent_dir; do
    [[ -n "$agent_dir" ]] || continue
    build_development_agent "$release_version" "$agent_dir" "$target_os" "$target_arch"
    agent_count=$((agent_count + 1))
  done < <(discover_agent_modules)
  ((agent_count > 0)) || die "no executable Agent modules were found under apps/agent"
}

build_development_for_restart() {
  if "$DRY_RUN"; then
    DEVELOPMENT_BUILD_STAGE="$DEV_ROOT/.build-dry-run"
  else
    mkdir -p "$DEV_ROOT"
    DEVELOPMENT_BUILD_STAGE="$(mktemp -d "$DEV_ROOT/.build.XXXXXXXX")"
  fi
  # Keep running executables and Agent identity data untouched until the build succeeds.
  (
    DEV_SERVER_DIR="$DEVELOPMENT_BUILD_STAGE/server"
    DEV_SERVER_BIN="$DEV_SERVER_DIR/vogo-server"
    DEV_AGENT_TEMPLATE_DIR="$DEVELOPMENT_BUILD_STAGE/templates"
    DEV_TOOL_DIR="$DEVELOPMENT_BUILD_STAGE/tools"
    AGENT_RUN_DIR="$DEVELOPMENT_BUILD_STAGE/agents"
    build_development_all
    validate_development_executables
  )
}

activate_development_build() {
  local agent_dir agent_type
  run_command "prepare active development directories" mkdir -p "$DEV_SERVER_DIR" "$DEV_AGENT_TEMPLATE_DIR" "$DEV_TOOL_DIR" "$AGENT_RUN_DIR"
  run_command "activate development Server" mv -f "$DEVELOPMENT_BUILD_STAGE/server/vogo-server" "$DEV_SERVER_BIN"
  run_command "activate development Agent templates" cp -R "$DEVELOPMENT_BUILD_STAGE/templates/." "$DEV_AGENT_TEMPLATE_DIR/"
  run_command "activate Agent bootstrap tool" mv -f "$DEVELOPMENT_BUILD_STAGE/tools/vogo-agent-pack" "$DEV_TOOL_DIR/vogo-agent-pack"
  while IFS= read -r agent_dir; do
    [[ -n "$agent_dir" ]] || continue
    agent_type="$(basename "$agent_dir")"
    run_command "activate development Agent: $agent_type" mv -f "$DEVELOPMENT_BUILD_STAGE/agents/vogo-agent-$agent_type" "$AGENT_RUN_DIR/vogo-agent-$agent_type"
  done < <(discover_agent_modules)
  if ! "$DRY_RUN"; then
    rm -rf -- "$DEVELOPMENT_BUILD_STAGE"
  fi
  DEVELOPMENT_BUILD_STAGE=""
}

build_all() {
  local release_version build_id agent_dir
  release_version="$(version)"
  validate_version "$release_version"
  [[ -n "$DEPLOY_CONFIG" ]] || die "missing environment name for the release build"
  build_id="$DEPLOY_ENV-${release_version//[^[:alnum:]._-]/-}-$(date -u +%Y%m%dT%H%M%SZ)-$$"
  BUILD_DIR="$RELEASE_ROOT/builds/$build_id"
  SERVER_BIN="$BUILD_DIR/server/vogo-server"
  require_command go
  require_command pnpm
  require_command gf
  run_command "prepare release directories" mkdir -p "$BUILD_DIR/server" "$BUILD_DIR/agents"
  build_release_frontends
  build_server_with_frontend "build Server with embedded frontend" "$DEPLOY_CONFIG" "$SERVER_RELEASE_TARGET"

  while IFS= read -r agent_dir; do
    [[ -n "$agent_dir" ]] || continue
    build_agent_templates "$release_version" "$agent_dir"
  done < <(discover_agent_modules)

  run_command "copy runtime configuration guide" cp "$REPO_ROOT/scripts/vogo/README.md" "$BUILD_DIR/RUNNING.md"
  run_command "write release metadata" bash -c 'printf "%s\n" "$1" > "$2"' _ "$release_version" "$BUILD_DIR/VERSION"
  run_command "activate release" ln -sfn "builds/$build_id" "$CURRENT_RELEASE"
  log "release directory: $BUILD_DIR"
}

build_release_frontends() {
  run_command "build frontend" pnpm --dir "$REPO_ROOT" --filter "$FRONTEND_PACKAGE" run build
  run_command "build portal" pnpm --dir "$REPO_ROOT" --filter "$PORTAL_PACKAGE" run build
}

# build_server_release builds only the Server (with both frontends and the chosen environment's config)
# into dist/vogo/server/<env>/vogo-server: the release Server that `make build ENV=<env>` produces.
build_server_release() {
  local release_version output_dir
  release_version="$(version)"
  validate_version "$release_version"
  output_dir="$RELEASE_ROOT/server/$DEPLOY_ENV"
  SERVER_BIN="$output_dir/vogo-server"
  require_command go
  require_command pnpm
  require_command gf
  run_command "prepare Server output directory" mkdir -p "$output_dir"
  build_release_frontends
  build_server_with_frontend "build Server with embedded frontend" "$DEPLOY_CONFIG" "$SERVER_RELEASE_TARGET"
  run_command "write release metadata" bash -c 'printf "%s\n" "$1" > "$2"' _ "$release_version" "$output_dir/VERSION"
  log "Server binary: $SERVER_BIN ($SERVER_RELEASE_TARGET, config $DEPLOY_CONFIG)"
}

package_all() {
  local release_id platform archive_name
  build_all
  release_id="$(basename "$BUILD_DIR")"
  platform="${SERVER_RELEASE_TARGET/\//-}"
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
      marker="$DEV_SERVER_BIN"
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

wait_for_development_server() {
  local health_url="${VOGO_DEV_SERVER_HEALTH_URL:-http://127.0.0.1:8888/api/v1/health}"
  local deadline
  if "$DRY_RUN"; then
    run_command "wait for development Server health" curl --fail --silent --show-error --max-time 1 "$health_url"
    return
  fi
  if is_truthy "${VOGO_DEV_SKIP_HEALTHCHECK:-}"; then
    log "development Server health wait is disabled"
    return
  fi
  require_command curl
  deadline=$((SECONDS + 30))
  while ((SECONDS < deadline)); do
    if curl --fail --silent --show-error --max-time 1 "$health_url" >/dev/null 2>&1; then
      log "development Server is healthy: $health_url"
      return
    fi
    if ! is_running server; then
      die "server exited before becoming healthy; inspect $LOG_DIR/server.log"
    fi
    sleep 0.5
  done
  die "server did not become healthy within 30 seconds: $health_url (inspect $LOG_DIR/server.log)"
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
  local server_config agent_template_dir runtime_config_dir agent_binary agent_component agent_count=0
  umask 077
  server_config="${VOGO_SERVER_CONFIG:-$SERVER_DIR/manifest/config}"
  agent_template_dir="${VOGO_AGENT_TEMPLATE_DIR:-$DEV_AGENT_TEMPLATE_DIR}"
  runtime_config_dir="$RUNTIME_DIR/server-config"
  [[ -z "${VOGO_AGENT_BEARER_TOKEN:-}" ]] || die "VOGO_AGENT_BEARER_TOKEN is not accepted by the unified launcher; Agent credentials are generated on the target machine"
  if ! "$DRY_RUN"; then
    [[ -f "$server_config/config.yaml" ]] || die "server config file is missing: $server_config/config.yaml"
    mkdir -p "$PID_DIR" "$LOG_DIR" "$AGENT_RUN_DIR"
    trap rollback_startup EXIT
  fi

  if is_truthy "${VOGO_DEV_SKIP_BUILD:-}"; then
    prepare_development_pki
    if "$DRY_RUN"; then
      log "reuse existing development executables in $DEV_ROOT"
    fi
    validate_development_executables
  else
    require_command go
    require_command pnpm
    require_command gf
    build_development_for_restart
  fi

  stop_all || die "managed services did not stop; refusing to replace or start executables"
  if [[ -n "$DEVELOPMENT_BUILD_STAGE" ]]; then
    activate_development_build
  fi
  validate_development_executables

  if ! "$DRY_RUN"; then
    ROLLBACK_STARTUP=true
  fi

  # The run mode comes from system.mode in the config (develop in the local config.yaml).
  write_development_server_config "$server_config/config.yaml" "$runtime_config_dir/config.yaml" "$agent_template_dir"
  start_process server "$DEV_SERVER_DIR" "$DEV_SERVER_BIN" "--gf.gcfg.path=$runtime_config_dir"
  wait_for_development_server
  while IFS= read -r agent_binary; do
    [[ -n "$agent_binary" ]] || continue
    agent_component="$(agent_component_name "$agent_binary")"
    start_process "$agent_component" "$(dirname "$agent_binary")" "$agent_binary"
    agent_count=$((agent_count + 1))
  done < <(development_agent_binaries)
  ((agent_count > 0)) || die "no runnable development Agents were found in $AGENT_RUN_DIR"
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
    done < <(discover_development_agent_binaries)
    printf '%s\n' "$PID_DIR/server.pid"
    return
  fi
  [[ -d "$PID_DIR" ]] || return 0
  find "$PID_DIR" -maxdepth 1 -type f \( -name 'agent-*.pid' -o -name 'server.pid' \) -print 2>/dev/null | sort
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
  local file component pid deadline failed=0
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
      if ! kill -TERM "$pid" 2>/dev/null && is_running "$component"; then
        log "$component could not be stopped; leaving its PID file in place"
        failed=1
        continue
      fi
      deadline=$((SECONDS + 30))
      while kill -0 "$pid" 2>/dev/null && ((SECONDS < deadline)); do
        sleep 1
      done
      if kill -0 "$pid" 2>/dev/null; then
        log "$component did not stop within 30 seconds; leaving it running"
        failed=1
        continue
      fi
    fi
    rm -f -- "$file"
    log "stopped $component"
  done < <(component_pid_files)
  return "$failed"
}

if [[ "${1:-}" == "--dry-run" ]]; then
  DRY_RUN=true
  shift
fi

case "${1:-}" in
  server)
    select_deploy_environment "${2:-}"
    build_server_release
    ;;
  build)
    select_deploy_environment "${2:-}"
    build_all
    ;;
  package)
    select_deploy_environment "${2:-}"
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
