#!/usr/bin/env bash
# Only disposable databases may be reset by the initialization/RLS test suite.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
if [[ "${VOGO_PG_INTEGRATION_RESET:-}" != "1" ]]; then
  echo 'Explicit VOGO_PG_INTEGRATION_RESET=1 is required for a disposable test database.' >&2
  exit 1
fi
python3 - <<'PY'
import os
import re
import sys
from urllib.parse import unquote, urlsplit

try:
    dsn = urlsplit(os.environ.get('VOGO_PG_INTEGRATION_DSN', ''))
    database = unquote(dsn.path)
    valid = (
        dsn.scheme in ('postgres', 'postgresql')
        and dsn.hostname and dsn.username
        and re.fullmatch(r'/vogo_deleted_test_[a-zA-Z0-9_]+', database)
        and len(database) <= 64 and database != '/vogo_deleted_test_sqlperf'
        and not dsn.fragment
        and (not dsn.query or re.fullmatch(r'sslmode=(disable|require|verify-ca|verify-full)', dsn.query))
    )
except ValueError:
    valid = False
if not valid:
    sys.exit('A PostgreSQL URL for vogo_deleted_test_<name> is required; no database was modified.')
try:
    address = urlsplit('//' + os.environ.get('VOGO_REDIS_INTEGRATION_ADDR', ''))
    valid_redis = (
        address.hostname and address.port and not address.username
        and not address.path and not address.query and not address.fragment
    )
except ValueError:
    valid_redis = False
if not valid_redis:
    sys.exit('VOGO_REDIS_INTEGRATION_ADDR must name a dedicated Redis host:port; no database was modified.')
PY

cd "$REPO_ROOT/server"
export VOGO_RUN_DB_TESTS=1
# Optional: VOGO_TEST_COVER_DIR=<dir> records statement coverage of every
# internal package. Full verification sets it and then fails on database calls that no test
# executed (sqlperf callsites -strict); the SQL performance test uses it too.
cover=()
set_cover() {
  cover=()
  [[ -n "${VOGO_TEST_COVER_DIR:-}" ]] || return 0
  mkdir -p "$VOGO_TEST_COVER_DIR"
  cover=("-coverpkg=vogo/internal/..." "-coverprofile=$VOGO_TEST_COVER_DIR/$1.out")
}
# Initialization tests recreate schemas. Finish them before any other package
# uses the database; do not let `go test ./...` choose the package order.
set_cover integration
VOGO_PG_SECURITY_ASSERT_INITIALIZED=0 go test -p=1 ${cover[@]+"${cover[@]}"} ./internal/test/integration -count=1

# The API sweep calls every route and changes platform-wide settings (master key,
# member login site) and platform rows. Run it after every other package.
api_sweep="vogo/internal/test/apisweep"
packages=()
package_list="$(go list ./...)"
while IFS= read -r package; do
  [[ "$package" == "vogo/internal/test/integration" || "$package" == "$api_sweep" ]] || packages+=("$package")
done <<< "$package_list"
[[ ${#packages[@]} -gt 0 ]] || { echo 'No server packages discovered.' >&2; exit 1; }
set_cover packages
VOGO_PG_INTEGRATION_RESET=0 VOGO_PG_SECURITY_ASSERT_INITIALIZED=1 \
  go test -p=1 ${cover[@]+"${cover[@]}"} "${packages[@]}" -count=1
set_cover apisweep
VOGO_PG_INTEGRATION_RESET=0 VOGO_PG_SECURITY_ASSERT_INITIALIZED=1 \
  go test -p=1 -timeout=30m ${cover[@]+"${cover[@]}"} "$api_sweep" -count=1
