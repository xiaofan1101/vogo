#!/usr/bin/env bash
# SQL 大数据量性能测试的入口（设计见 docs/vogo/design/2026-12-14-sql-performance-test.md）。
#
# 用法：scripts/vogo/perf/sqlperf.sh <命令> [参数]
#   start              起性能测试专用的 PostgreSQL 容器（只监听 127.0.0.1，免密码，不碰开发用的 vogo-postgres）
#   record             跑一遍完整连库测试，采集代码发出的全部 SQL，写到输出目录的 record/
#   all [N]            start、record，再按档位基数 N（默认 10000000）装大库、跑三层测试、出报告；同档位、同一版
#                      初始化 SQL 的大库已装好时直接复用（要重装：tool prepare -n N -force）
#   tool <子命令> ...   直接调用 hack/tools/sqlperf（prepare、check、bench、scenario、tenants、callsites、report）
#   destroy            删除性能测试容器、数据卷和临时 Redis，连同保留复用的大库（重装 1000 万档要 20 分钟上下）
#
# 输出目录默认 apps/server/temp/sqlperf（不进仓库），可用 SQLPERF_OUT 改。
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
SERVER_DIR="$REPO_ROOT/apps/server"
CONTAINER="vogo-postgres-perf"
VOLUME="vogo-postgres-perf-data"
REDIS_CONTAINER="vogo-redis-perf"
PG_PORT="${SQLPERF_PG_PORT:-15433}"
REDIS_PORT="${SQLPERF_REDIS_PORT:-16390}"
IMAGE="${SQLPERF_PG_IMAGE:-postgres:18.7}"
OUT="${SQLPERF_OUT:-$SERVER_DIR/temp/sqlperf}"
DSN_BASE="postgres://postgres@127.0.0.1:${PG_PORT}"

# 参数接近 RDS 默认参数组：shared_buffers 取内存的 25%（Docker 虚拟机 8 GB），work_mem 4 MB。
start_postgres() {
  if docker ps --format '{{.Names}}' | grep -qx "$CONTAINER"; then
    return
  fi
  if docker ps -a --format '{{.Names}}' | grep -qx "$CONTAINER"; then
    docker start "$CONTAINER" >/dev/null
  else
    docker run -d --name "$CONTAINER" -p "127.0.0.1:${PG_PORT}:5432" \
      -e POSTGRES_HOST_AUTH_METHOD=trust -v "${VOLUME}:/var/lib/postgresql" --shm-size=1g "$IMAGE" \
      -c shared_buffers=2GB -c effective_cache_size=6GB -c work_mem=4MB -c maintenance_work_mem=1GB \
      -c max_wal_size=16GB -c checkpoint_timeout=15min -c max_connections=200 -c track_io_timing=on \
      -c max_parallel_maintenance_workers=4 -c random_page_cost=4 >/dev/null
  fi
  for _ in $(seq 1 60); do
    docker exec "$CONTAINER" pg_isready -U postgres -q && return
    sleep 1
  done
  echo "PostgreSQL in $CONTAINER did not become ready" >&2
  exit 1
}

start_redis() {
  if ! docker ps --format '{{.Names}}' | grep -qx "$REDIS_CONTAINER"; then
    docker rm -f "$REDIS_CONTAINER" >/dev/null 2>&1 || true
    docker run -d --rm --name "$REDIS_CONTAINER" -p "127.0.0.1:${REDIS_PORT}:6379" redis:7-alpine >/dev/null
  fi
}

# 初始化和角色回归会修改实例级角色。采集只用一次性实例，不能和常驻样本库共用。
record() (
  start_redis
  local db="vogo_deleted_test_sqlperf_record" cid addr password
  password="$(openssl rand -hex 24)"
  cid="$(POSTGRES_PASSWORD="$password" docker run -d --rm -p 127.0.0.1::5432 \
    -e POSTGRES_PASSWORD -e POSTGRES_DB="$db" "$IMAGE")"
  trap 'docker stop "$cid" >/dev/null' EXIT
  addr="$(docker port "$cid" 5432/tcp)"
  for _ in $(seq 1 60); do
    docker exec "$cid" pg_isready -h 127.0.0.1 -U postgres -d "$db" -q && break
    sleep 1
  done
  docker exec "$cid" pg_isready -h 127.0.0.1 -U postgres -d "$db" -q
  rm -rf "$OUT/record" "$OUT/cover"
  mkdir -p "$OUT/record"
  local status=0
  (cd "$SERVER_DIR" && VOGO_PG_INTEGRATION_DSN="postgres://postgres:${password}@${addr}/${db}?sslmode=disable" \
    VOGO_REDIS_INTEGRATION_ADDR="127.0.0.1:${REDIS_PORT}" VOGO_PG_INTEGRATION_RESET=1 \
    VOGO_SQLPERF_RECORD_DIR="$OUT/record" VOGO_TEST_COVER_DIR="$OUT/cover" VOGO_APISWEEP_OUT="$OUT" \
    bash "$REPO_ROOT/scripts/vogo/ci/test-postgres.sh") \
    >"$OUT/record.log" 2>&1 || status=$?
  echo "record finished (test suite exit $status); $(ls "$OUT/record" | wc -l | tr -d ' ') files in $OUT/record"
  local profiles=("$OUT"/cover/*.out)
  [[ -f "${profiles[0]}" ]] || return 1
  local IFS=,
  tool callsites -coverprofile "${profiles[*]}"
)

tool() {
  (cd "$SERVER_DIR" && go run ./hack/tools/sqlperf -dsn-base "$DSN_BASE" -container "$CONTAINER" -image "$IMAGE" \
    -out "$OUT" "$@")
}

case "${1:-}" in
  start) start_postgres ;;
  record) record ;;
  tool)
    shift
    case "${1:-}" in
      callsites|report) ;; # 只读源码和已有结果，不启动数据库
      *) start_postgres ;;
    esac
    tool "$@"
    ;;
  all)
    scale="${2:-10000000}"
    start_postgres
    record
    tool prepare -n "$scale"
    tool check
    tool bench
    tool scenario
    tool tenants
    tool report
    ;;
  destroy)
    docker rm -f "$CONTAINER" "$REDIS_CONTAINER" >/dev/null 2>&1 || true
    docker volume rm "$VOLUME" >/dev/null 2>&1 || true
    ;;
  *)
    sed -n 2,12p "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
    exit 2
    ;;
esac
