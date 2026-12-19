#!/usr/bin/env bash
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
fixture="$(mktemp -d)"
trap 'rm -rf "$fixture"' EXIT
export CI_PG_CALLS="$fixture/calls"
mkdir "$fixture/bin"
cat > "$fixture/bin/go" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
if [[ "$1" == list ]]; then
  # 把接口巡检放在普通包之间，验证它会被单独移到最后，且只执行一次。
  printf '%s\n' vogo/internal/library/pgmodel vogo/internal/test/integration vogo/internal/test/apisweep vogo/internal/service/flowcenter vogo/internal/cmd
  exit 0
fi
printf '%s | db=%s reset=%s security=%s\n' "$*" "${VOGO_RUN_DB_TESTS:-}" "${VOGO_PG_INTEGRATION_RESET:-}" "${VOGO_PG_SECURITY_ASSERT_INITIALIZED:-}" >> "$CI_PG_CALLS"
[[ "${CI_PG_FAIL_INIT:-0}" != 1 ]]
SH
chmod +x "$fixture/bin/go"
export PATH="$fixture/bin:$PATH"
export VOGO_PG_INTEGRATION_RESET=1
export VOGO_PG_INTEGRATION_DSN='postgres://test:test@localhost/vogo_deleted_test_runner'
export VOGO_REDIS_INTEGRATION_ADDR='127.0.0.1:16379'
bash "$REPO_ROOT/scripts/vogo/ci/test-postgres.sh"
python3 - <<'PY'
import os
from pathlib import Path
calls = Path(os.environ['CI_PG_CALLS']).read_text().splitlines()
assert calls == [
    'test -p=1 ./internal/test/integration -count=1 | db=1 reset=1 security=0',
    'test -p=1 vogo/internal/library/pgmodel vogo/internal/service/flowcenter vogo/internal/cmd -count=1 | db=1 reset=0 security=1',
    'test -p=1 vogo/internal/test/apisweep -count=1 | db=1 reset=0 security=1',
], calls
PY
: > "$CI_PG_CALLS"
if CI_PG_FAIL_INIT=1 bash "$REPO_ROOT/scripts/vogo/ci/test-postgres.sh"; then exit 1; fi
[[ "$(wc -l < "$CI_PG_CALLS" | tr -d ' ')" == 1 ]]
for dsn in '' 'postgres://test:test@localhost/vogo' 'postgres://test:test@localhost/%76ogo' 'invalid'; do
  : > "$CI_PG_CALLS"
  if VOGO_PG_INTEGRATION_DSN="$dsn" bash "$REPO_ROOT/scripts/vogo/ci/test-postgres.sh" 2>/dev/null; then exit 1; fi
  [[ ! -s "$CI_PG_CALLS" ]]
done
if VOGO_PG_INTEGRATION_RESET=0 bash "$REPO_ROOT/scripts/vogo/ci/test-postgres.sh" 2>/dev/null; then exit 1; fi
for address in '' 'localhost' 'localhost:0' 'localhost:65536'; do
  : > "$CI_PG_CALLS"
  if VOGO_REDIS_INTEGRATION_ADDR="$address" bash "$REPO_ROOT/scripts/vogo/ci/test-postgres.sh" 2>/dev/null; then exit 1; fi
  [[ ! -s "$CI_PG_CALLS" ]]
done
echo 'PostgreSQL CI runner tests passed.'
