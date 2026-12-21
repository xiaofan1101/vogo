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
    'test -p=1 -timeout=30m vogo/internal/test/apisweep -count=1 | db=1 reset=0 security=1',
], calls
PY
: > "$CI_PG_CALLS"
if CI_PG_FAIL_INIT=1 bash "$REPO_ROOT/scripts/vogo/ci/test-postgres.sh"; then exit 1; fi
[[ "$(wc -l < "$CI_PG_CALLS" | tr -d ' ')" == 1 ]]
for dsn in '' 'postgres://test:test@localhost/vogo' 'postgres://test:test@localhost/%76ogo' \
  'postgres://test:test@localhost/vogo_deleted_test_sqlperf' \
  'postgres://test:test@localhost/vogo_deleted_test_runner?dbname=vogo' 'invalid'; do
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

# The restricted connection must be checked before the business tests. A Go
# process that returns zero without executing every case is a gate failure.
cat > "$fixture/bin/go" <<'PY'
#!/usr/bin/env python3
import json
import os
import sys
from pathlib import Path

assert os.environ["VOGO_PG_INTEGRATION_RESET"] == "0"
assert os.environ["VOGO_PG_SECURITY_ASSERT_INITIALIZED"] == "1"
assert os.environ["VOGO_RUN_DB_TESTS"] == "1"
assert os.environ["VOGO_PG_INTEGRATION_DSN"].startswith("postgres://vogo_app:")
assert os.environ["VOGO_PG_PARTITION_CLEANUP_DSN"].startswith("postgres://owner:")
package = sys.argv[-1]
pattern = sys.argv[sys.argv.index("-run") + 1]
names = pattern.removeprefix("^(").removesuffix(")$").split("|")
with Path(os.environ["CI_PG_CALLS"]).open("a") as out:
    out.write(package + " " + str(len(names)) + "\n")
for index, name in enumerate(names):
    mode = os.environ.get("CI_PG_MOCK", "") if index == 0 else ""
    if mode == "missing":
        continue
    def emit(action, test):
        print(json.dumps({"Action": action, "Package": package, "Test": test}))
    emit("run", name)
    if mode == "subskip":
        emit("skip", name + "/subtest")
    emit("skip" if mode == "skip" else "pass", name)
if os.environ.get("CI_PG_MOCK") == "fail":
    print(os.environ["VOGO_PG_INTEGRATION_DSN"], file=sys.stderr)
    sys.exit(1)
PY
chmod +x "$fixture/bin/go"
role_runner="$REPO_ROOT/scripts/vogo/ci/test-postgres-role.sh"
export VOGO_PG_INTEGRATION_RESET=0
export VOGO_PG_INTEGRATION_DSN='postgres://vogo_app:role-test-only@localhost/vogo_deleted_test_runner?sslmode=disable'
export VOGO_PG_PARTITION_CLEANUP_DSN='postgres://owner:owner-test-only@localhost:5432/vogo_deleted_test_runner?sslmode=disable'
: > "$CI_PG_CALLS"
bash "$role_runner"
[[ "$(head -n 1 "$CI_PG_CALLS")" == 'vogo/internal/cmd 1' ]]
[[ "$(awk '{tests += $2} END {print tests}' "$CI_PG_CALLS")" == 22 ]]
for mode in missing skip subskip fail; do
  : > "$CI_PG_CALLS"
  if CI_PG_MOCK="$mode" bash "$role_runner" >"$fixture/log" 2>&1; then exit 1; fi
  [[ "$(cat "$CI_PG_CALLS")" == 'vogo/internal/cmd 1' ]]
  if grep -q 'test-only' "$fixture/log"; then exit 1; fi
done
: > "$CI_PG_CALLS"
for dsn in '' 'postgres://owner@localhost/vogo' 'postgres://owner@localhost/other' \
  'postgres://owner@localhost/vogo_deleted_test_other' 'postgres://owner@localhost:5433/vogo_deleted_test_runner' \
  'postgres://vogo_app@localhost/vogo_deleted_test_runner' 'postgres://owner@localhost/vogo_deleted_test_runner?options=other'; do
  if VOGO_PG_PARTITION_CLEANUP_DSN="$dsn" bash "$role_runner" 2>/dev/null; then exit 1; fi
done
if VOGO_PG_INTEGRATION_DSN="$VOGO_PG_PARTITION_CLEANUP_DSN" bash "$role_runner" 2>/dev/null; then exit 1; fi
if VOGO_PG_INTEGRATION_RESET=1 bash "$role_runner" 2>/dev/null; then exit 1; fi
if VOGO_REDIS_INTEGRATION_ADDR='' bash "$role_runner" 2>/dev/null; then exit 1; fi
for database in vogo vogo_deleted_test_sqlperf; do
  if VOGO_PG_INTEGRATION_DSN="postgres://vogo_app@localhost/$database" \
    VOGO_PG_PARTITION_CLEANUP_DSN="postgres://owner@localhost/$database" bash "$role_runner" 2>/dev/null; then exit 1; fi
done
[[ ! -s "$CI_PG_CALLS" ]]
echo 'Restricted PostgreSQL CI runner tests passed.'

# SQL 采集不得在常驻性能实例上重建库或修改账号，失败退出也要释放自己的临时容器。
mkdir -p "$fixture/perf/scripts/vogo/"{perf,ci} "$fixture/perf/apps/server"
cp "$REPO_ROOT/scripts/vogo/perf/sqlperf.sh" "$fixture/perf/scripts/vogo/perf/"
cat >"$fixture/bin/docker" <<'SH'
#!/usr/bin/env bash
set -eu
case "$1" in
  ps) echo vogo-redis-perf ;;
  run)
    [[ "$*" == *"127.0.0.1::5432"* && "$*" == *"POSTGRES_DB=vogo_deleted_test_sqlperf_record"* ]]
    [[ -n "$POSTGRES_PASSWORD" ]]
    echo test-collector ;;
  port) [[ "$2" == test-collector ]] && echo 127.0.0.1:15472 ;;
  exec) [[ "$2" == test-collector && "$3" == pg_isready ]] ;;
  stop) [[ "$2" == test-collector ]] && echo stopped >> "$CI_PG_CALLS" ;;
  *) exit 1 ;;
esac
SH
chmod +x "$fixture/bin/docker"
cat >"$fixture/perf/scripts/vogo/ci/test-postgres.sh" <<'SH'
set -eu
[[ "$VOGO_PG_INTEGRATION_DSN" == postgres://postgres:*@127.0.0.1:15472/vogo_deleted_test_sqlperf_record?sslmode=disable ]]
echo sampled >> "$CI_PG_CALLS"
exit 1
SH
: > "$CI_PG_CALLS"
if SQLPERF_OUT="$fixture/perf/report" bash "$fixture/perf/scripts/vogo/perf/sqlperf.sh" record >/dev/null; then
  echo 'Empty SQL collection reported success.' >&2
  exit 1
fi
[[ "$(cat "$CI_PG_CALLS")" == $'sampled\nstopped' ]]
echo 'SQL collection is isolated from persistent databases.'
