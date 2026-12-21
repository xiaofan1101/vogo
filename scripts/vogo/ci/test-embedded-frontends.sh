#!/usr/bin/env bash
# Exercise the release packager in a disposable source tree using the two frontends built by CI.
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
stage="$(mktemp -d)"
trap 'rm -rf -- "$stage"' EXIT
repo="$stage/repo"
marker="fixture-config-$$-must-not-leak"
mkdir -p "$repo/scripts/vogo" "$repo/apps/server/manifest/config" "$stage/cwd" "$stage/bin"
cp "$REPO_ROOT/scripts/vogo/vogo.sh" "$REPO_ROOT/scripts/vogo/README.md" "$repo/scripts/vogo/"
# Exclude local settings and build outputs. Copy source, module files and go:embed inputs only.
python3 - "$REPO_ROOT" "$repo" <<'PY'
from pathlib import Path
import os, shutil, sys
src, dest = map(Path, sys.argv[1:])
for project in ("apps/server", "apps/agent"):
    for root, dirs, files in os.walk(src / project):
        dirs[:] = [d for d in dirs if d not in {"temp", "logs", "node_modules", "dist", "vendor", ".dev", "credentials"}]
        for filename in files:
            f = Path(root, filename)
            rel = f.relative_to(src)
            if f.is_symlink() or filename == "zz_build_pack_data.go":
                continue
            if not (filename in {"go.mod", "go.sum", "go.work", "go.work.sum"} or
                    f.suffix in {".go", ".py", ".html", ".json", ".xdb", ".md", ".s", ".h", ".c"} or
                    str(rel) == "apps/server/hack/config.yaml"):
                continue
            target = dest / rel
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(f, target)
PY
for app in web-antd-vogo portal; do
  [[ -s "$REPO_ROOT/apps/$app/dist/index.html" ]] || { echo "Build $app first." >&2; exit 1; }
  mkdir -p "$repo/apps/$app/dist"
  cp -R "$REPO_ROOT/apps/$app/dist/." "$repo/apps/$app/dist/"
done
# pnpm has already built these exact products. All resource, Go and archive steps run unchanged.
cat > "$stage/bin/pnpm" <<'SH'
#!/usr/bin/env bash
set -eu
[[ "$1" == --dir && "$3" == --filter && "$5" == run && "$6" == build && $# == 6 ]]
case "$4" in
  @vben/web-antd-vogo|@vben/portal) test -s "$2/apps/${4#@vben/}/dist/index.html" ;;
  *) exit 1 ;;
esac
SH
chmod +x "$stage/bin/pnpm"
export PATH="$stage/bin:$PATH" VOGO_RELEASE_DIR="$stage/release" VOGO_VERSION=release-smoke
export VOGO_SERVER_TARGET="$(go env GOOS)/$(go env GOARCH)" VOGO_AGENT_TARGETS="$(go env GOOS)/$(go env GOARCH)"
export VOGO_AGENT_BASE_CONFIG="$stage/agent.yaml" VOGO_AGENT_SERVER_CA="$stage/pki/server-ca.crt"
export VOGO_TEST_EXCLUDED_MARKER="$marker"
printf 'system: {mode: %s}\n' "$marker" > "$repo/apps/server/manifest/config/config.yaml"
cp "$repo/apps/server/manifest/config/config.yaml" "$stage/cwd/config.yaml"
bash "$REPO_ROOT/scripts/vogo/generate-agent-pki.sh" --out-dir "$stage/pki" >"$stage/keys.log" 2>&1
run_package() {
  (cd "$repo" && bash scripts/vogo/vogo.sh package) >>"$stage/build.log" 2>&1
}
reject_input() {
  if run_package || [[ -e "$VOGO_RELEASE_DIR" ]] || LC_ALL=C grep -aFq "$marker" "$stage/build.log"; then
    echo 'Invalid Agent input was accepted, published or logged.' >&2
    exit 1
  fi
}
printf 'server: {url: "wss://localhost", bearerToken: "%s"}\n' "$marker" > "$VOGO_AGENT_BASE_CONFIG"
reject_input
printf 'server: {url: "wss://localhost"}\n# %s\n' "$marker" > "$VOGO_AGENT_BASE_CONFIG"
cp "$VOGO_AGENT_SERVER_CA" "$stage/not-public.pem"
printf '\n-----BEGIN PRIVATE KEY-----\n%s\n-----END PRIVATE KEY-----\n' "$marker" >> "$stage/not-public.pem"
VOGO_AGENT_SERVER_CA="$stage/not-public.pem" reject_input
# A concurrent development build may own the generated Agent source. The release
# must see its own validated template throughout the test and compile steps.
other_pack="$repo/apps/agent/task/internal/packed/zz_build_pack_data.go"
printf 'package otherbuild\n// %s\n' "$marker" > "$other_pack"
run_package || { echo 'Release resource verification or packaging failed.' >&2; tail -20 "$stage/build.log" | grep -vF "$marker" >&2; exit 1; }
grep -Fq "$marker" "$other_pack" || { echo 'Release replaced another Agent build input.' >&2; exit 1; }
mkdir "$stage/unpacked"
tar -xzf "$VOGO_RELEASE_DIR"/packages/*.tar.gz -C "$stage/unpacked"
[[ -s "$stage/unpacked/agents/vogo-agent-task-${VOGO_AGENT_TARGETS/\//-}" ]]
# The Go packed tests verify the decoded resource contents before compilation.
if LC_ALL=C grep -aFq "$marker" "$stage/build.log" "$stage/unpacked"/{agents/*,server/*,VERSION,RUNNING.md}; then
  echo 'Configuration marker in archive or build log.' >&2
  exit 1
fi
cp "$stage/unpacked/server/vogo-server" "$stage/bin/vogo-server"

cd "$stage/cwd"
"$stage/bin/vogo-server" version
expect_config_failure() {
  local expected="$1" output status=0
  shift
  output="$("$stage/bin/vogo-server" "$@" 2>&1)" || status=$?
  if [[ "$status" != 3 || "$output" != *"$expected"* || "$output" == *"$marker"* ]]; then
    echo 'Release Server must reject an invalid configuration without leaking its contents.' >&2
    exit 1
  fi
}
expect_config_failure "无法读取" --gf.gcfg.path="$stage/cwd"
expect_config_failure "无法读取" encryption check
cp config.yaml "$stage/bin/config.yaml"
chmod 0400 "$stage/bin/config.yaml"
expect_config_failure "system.mode"
expect_config_failure "system.mode" encryption check
