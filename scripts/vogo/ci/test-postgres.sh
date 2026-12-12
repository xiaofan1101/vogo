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
from urllib.parse import unquote, urlparse

try:
    dsn = urlparse(os.environ.get('VOGO_PG_INTEGRATION_DSN', ''))
    valid = (
        dsn.scheme in ('postgres', 'postgresql')
        and dsn.hostname and dsn.username
        and re.fullmatch(r'/vogo_deleted_test_[a-zA-Z0-9_]+', unquote(dsn.path))
    )
except ValueError:
    valid = False
if not valid:
    sys.exit('A PostgreSQL URL for vogo_deleted_test_<name> is required; no database was modified.')
try:
    address = urlparse('//' + os.environ.get('VOGO_REDIS_INTEGRATION_ADDR', ''))
    valid_redis = (
        address.hostname and address.port and not address.username
        and not address.path and not address.query and not address.fragment
    )
except ValueError:
    valid_redis = False
if not valid_redis:
    sys.exit('VOGO_REDIS_INTEGRATION_ADDR must name a dedicated Redis host:port; no database was modified.')
PY

cd "$REPO_ROOT/apps/server"
export VOGO_RUN_DB_TESTS=1
# Initialization tests recreate schemas. Finish them before any other package
# uses the database; do not let `go test ./...` choose the package order.
VOGO_PG_SECURITY_ASSERT_INITIALIZED=0 go test -p=1 ./internal/test/integration -count=1

packages=()
package_list="$(go list ./...)"
while IFS= read -r package; do
  [[ "$package" == "vogo/internal/test/integration" ]] || packages+=("$package")
done <<< "$package_list"
[[ ${#packages[@]} -gt 0 ]] || { echo 'No server packages discovered.' >&2; exit 1; }
VOGO_PG_INTEGRATION_RESET=0 VOGO_PG_SECURITY_ASSERT_INITIALIZED=1 \
  go test -p=1 "${packages[@]}" -count=1
