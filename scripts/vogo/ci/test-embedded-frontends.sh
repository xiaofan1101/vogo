#!/usr/bin/env bash
# Verify real gf-packed product resources and compile without starting services.
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
SERVER_DIR="$REPO_ROOT/apps/server"
packed_file="$SERVER_DIR/internal/packed/zz_build_pack_data.go"
[[ ! -e "$packed_file" ]] || { echo 'Another resource build is in progress.' >&2; exit 1; }
for app in web-antd-vogo portal; do
  [[ -s "$REPO_ROOT/apps/$app/dist/index.html" ]] || { echo "Build $app first." >&2; exit 1; }
done
stage="$(mktemp -d)"
cleanup() {
  rm -f -- "$packed_file"
  rm -rf -- "$stage"
}
trap cleanup EXIT
mkdir -p "$stage/resource/public/admin" "$stage/resource/public/portal"
cp -R "$REPO_ROOT/apps/web-antd-vogo/dist/." "$stage/resource/public/admin/"
cp -R "$REPO_ROOT/apps/portal/dist/." "$stage/resource/public/portal/"
gf pack "$stage/resource" "$stage/zz_build_pack_data.go" -n=packed
mv "$stage/zz_build_pack_data.go" "$packed_file"
VOGO_VERIFY_PACKED_FRONTEND=1 go -C "$SERVER_DIR" test ./internal/packed -run TestEmbeddedProductFrontends -count=1
CGO_ENABLED=0 go -C "$SERVER_DIR" build -o "$stage/vogo-server" .
