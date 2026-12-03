#!/usr/bin/env bash
# deploy/ 部署文件与整库备份脚本的契约测试。
#
# 默认只在临时目录里测试：脚本语法、保留策略（伪造日期的备份目录）、拒绝路径、init-env.sh 生成的 .env，
# 以及本机有 docker compose 时用生成的 .env 校验 docker-compose.yml（只校验，不拉取镜像、不启动容器）。
#
# 设置 VOGO_BACKUP_IT_CONTAINER=<本机 PostgreSQL 16 容器名> 时追加集成测试：在该容器里新建一次性库
# vogo_deleted_test_bak，用 manifest/sql 初始化并建一个 isolated 租户 schema，备份后恢复到
# vogo_deleted_test_bak_restore，逐表核对行数、属主、权限和库级授权，最后删除这两个库。两个库已存在时拒绝运行。
# 初始化 SQL 会对集群级角色 vogo_app / vogo_ddl / vogo_schema_owner 执行与初始化脚本相同的 ALTER ROLE，不改密码。

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." && pwd)"
DEPLOY_DIR="$REPO_ROOT/deploy"
BACKUP_SCRIPT="$DEPLOY_DIR/backup/vogo-backup.sh"
RESTORE_SCRIPT="$DEPLOY_DIR/backup/vogo-restore.sh"
WORK="$(mktemp -d)"
IT_CREATED_DATABASES=""

cleanup() {
  local database
  for database in $IT_CREATED_DATABASES; do
    docker exec "$VOGO_BACKUP_IT_CONTAINER" dropdb -U postgres --if-exists "$database" >/dev/null 2>&1 || true
  done
  rm -rf -- "$WORK"
}
trap cleanup EXIT

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  exit 1
}

assert_contains() {
  [[ "$1" == *"$2"* ]] || fail "expected output to contain: $2"
}

# 建一个伪造的完整备份目录（文件内容无意义，只用于保留策略测试）。
fake_backup() {
  local dir="$1/$2" name
  mkdir -p "$dir"
  for name in db.dump files.tar.gz database-acl.tsv MANIFEST SHA256SUMS; do
    printf 'fixture\n' >"$dir/$name"
  done
}

# 按日期范围生成每天 03:00 的伪造备份；第三个参数是要跳过的日期（模拟失败），可为空。
fake_daily_range() {
  local root="$1" start="$2" end="$3" skip="${4:-}" day
  day="$start"
  while [[ "$day" < "$end" || "$day" == "$end" ]]; do
    [[ "$day" == "$skip" ]] || fake_backup "$root" "vogo-$day-030000"
    if date --version >/dev/null 2>&1; then
      day="$(date -d "$day + 1 day" +%Y%m%d)"
    else
      day="$(date -j -v+1d -f %Y%m%d "$day" +%Y%m%d)"
    fi
  done
}

remaining_backups() {
  find "$1" -mindepth 1 -maxdepth 1 -name 'vogo-*' -type d -print | sed 's#.*/##' | LC_ALL=C sort | tr '\n' ' '
}

for script in "$DEPLOY_DIR/init-env.sh" "$DEPLOY_DIR"/backup/*.sh; do
  bash -n "$script"
done
assert_contains "$("$BACKUP_SCRIPT" --help)" "vogo-backup.sh prune --dry-run"
assert_contains "$("$RESTORE_SCRIPT" --help)" "vogo-restore.sh counts"

# ---- 保留策略：正常每日备份，最新一天还有一份手工备份，11-22（周日）那次失败 ----
scenario="$WORK/retention"
mkdir -p "$scenario"
fake_daily_range "$scenario" 20261020 20261202 20261122
fake_backup "$scenario" vogo-20261202-101500
# 不符合命名规则的一律不碰：人工留存的备份、无效日期、同名文件；残留的临时目录在持锁后清理。
fake_backup "$scenario" keep-before-upgrade-20261101
fake_backup "$scenario" vogo-20261301-030000
printf 'not a backup\n' >"$scenario/vogo-20261101-030000.txt"
fake_backup "$scenario" .partial-vogo-20261001-030000
# 会被删除的目录里有一个不属于备份的文件：删掉备份文件、保留目录并以非零状态提醒。
printf 'operator notes\n' >"$scenario/vogo-20261020-030000/notes.txt"

dry_output="$(BACKUP_DIR="$scenario" "$BACKUP_SCRIPT" prune --dry-run)"
assert_contains "$dry_output" "将删除 vogo-20261202-030000（--dry-run，未删除）"
[[ -d "$scenario/vogo-20261019-030000" || -d "$scenario/vogo-20261020-030000" ]] || fail "dry-run must not delete backups"
[[ -d "$scenario/vogo-20261125-030000" ]] || fail "dry-run must not delete backups"

if BACKUP_DIR="$scenario" "$BACKUP_SCRIPT" prune >"$WORK/prune.out" 2>&1; then
  fail "prune must exit non-zero when a directory holds foreign files"
fi
assert_contains "$(cat "$WORK/prune.out")" "1 个目录未能完整删除"
expected="vogo-20261020-030000 vogo-20261108-030000 vogo-20261115-030000 vogo-20261121-030000 vogo-20261126-030000 vogo-20261127-030000 vogo-20261128-030000 vogo-20261129-030000 vogo-20261130-030000 vogo-20261201-030000 vogo-20261202-101500 vogo-20261301-030000 "
actual="$(remaining_backups "$scenario")"
[[ "$actual" == "$expected" ]] || fail "unexpected retention result: $actual"
[[ "$(ls -A "$scenario/vogo-20261020-030000")" == "notes.txt" ]] || fail "only backup files may be removed from a directory with foreign files"
[[ -d "$scenario/keep-before-upgrade-20261101" && -f "$scenario/vogo-20261101-030000.txt" ]] || fail "files outside the naming rule must be kept"
[[ ! -e "$scenario/.partial-vogo-20261001-030000" ]] || fail "stale partial backup must be removed"
for kept in vogo-20261108-030000 vogo-20261202-101500; do
  [[ -f "$scenario/$kept/db.dump" ]] || fail "kept backup lost its files: $kept"
done
[[ -f "$scenario/vogo-backup.log" ]] || fail "prune must write the log file"
grep -q '删除 vogo-20261202-030000' "$scenario/vogo-backup.log" || fail "log must record deletions"

# ---- 备份停了一个多月：仍按目录名保留最近的 7 天 + 4 周，不因为「离今天太久」全删 ----
gap="$WORK/gap"
mkdir -p "$gap"
fake_daily_range "$gap" 20260901 20260930
BACKUP_DIR="$gap" "$BACKUP_SCRIPT" prune >/dev/null
expected="vogo-20260906-030000 vogo-20260913-030000 vogo-20260920-030000 vogo-20260924-030000 vogo-20260925-030000 vogo-20260926-030000 vogo-20260927-030000 vogo-20260928-030000 vogo-20260929-030000 vogo-20260930-030000 "
actual="$(remaining_backups "$gap")"
[[ "$actual" == "$expected" ]] || fail "unexpected retention after a gap: $actual"

# ---- 自定义保留数：只留最新一份 ----
minimal="$WORK/minimal"
mkdir -p "$minimal"
fake_daily_range "$minimal" 20261125 20261202
KEEP_DAILY=1 KEEP_WEEKLY=0 BACKUP_DIR="$minimal" "$BACKUP_SCRIPT" prune >/dev/null
[[ "$(remaining_backups "$minimal")" == "vogo-20261202-030000 " ]] || fail "KEEP_DAILY=1 KEEP_WEEKLY=0 must keep only the newest backup"

# ---- 参数校验 ----
if KEEP_DAILY=0 BACKUP_DIR="$minimal" "$BACKUP_SCRIPT" prune >/dev/null 2>&1; then
  fail "KEEP_DAILY=0 must be rejected"
fi
if BACKUP_DIR="$WORK/missing" "$BACKUP_SCRIPT" prune >/dev/null 2>&1; then
  fail "missing BACKUP_DIR must be rejected"
fi
if BACKUP_DIR="$minimal" FILES_DIR="$WORK" FILES_SUBDIRS="../etc" "$BACKUP_SCRIPT" >/dev/null 2>&1; then
  fail "FILES_SUBDIRS must not escape FILES_DIR"
fi
if "$RESTORE_SCRIPT" database "$minimal/vogo-20261202-030000" 'Bad;Name' >/dev/null 2>&1; then
  fail "restore must reject unsafe database names"
fi

# ---- init-env.sh：生成全部必填密钥、权限 600、拒绝覆盖 ----
env_file="$WORK/compose/.env"
mkdir -p "$WORK/compose"
"$DEPLOY_DIR/init-env.sh" "$env_file" >/dev/null
[[ "$(ls -l "$env_file" | cut -c1-10)" == "-rw-------" ]] || fail ".env must be created with mode 600"
check_length() {
  local name="$1" length="$2" value
  value="$(sed -n "s/^$name=//p" "$env_file")"
  [[ "${#value}" -eq "$length" && "$value" =~ ^[0-9a-f]+$ ]] || fail "$name must be $length hex characters"
}
for name in VOGO_JWT_ACCESS_SECRET VOGO_JWT_MEMBER_ACCESS_SECRET VOGO_OPENAPI_CREDENTIAL_SECRET VOGO_MEMBER_IDENTITY_HASH_KEY; do
  check_length "$name" 64
done
for name in VOGO_PAYMENT_CONFIG_AES_KEY VOGO_CONFIG_CENTER_AES_KEY VOGO_JOB_CENTER_AES_KEY VOGO_AGENT_MANAGER_AES_KEY; do
  check_length "$name" 32
done
for name in VOGO_DB_PASSWORD VOGO_DB_DDL_PASSWORD VOGO_DB_ADMIN_PASSWORD VOGO_REDIS_PASSWORD; do
  check_length "$name" 48
done
[[ "$(sed -n 's/^VOGO_DOMAIN=//p' "$env_file")" == "" ]] || fail "site variables must stay empty"
if "$DEPLOY_DIR/init-env.sh" "$env_file" >/dev/null 2>&1; then
  fail "init-env.sh must refuse to overwrite an existing .env"
fi
[[ "$(grep -c '^VOGO_' "$DEPLOY_DIR/.env.example")" -eq "$(grep -c '^VOGO_' "$env_file")" ]] || fail ".env must keep every variable from .env.example"
grep -Eq '^[A-Z0-9_]+=.+' "$DEPLOY_DIR/.env.example" && fail ".env.example must not contain values"

# ---- docker-compose.yml：缺少必填变量时报错；填好后通过（-q 只校验，不输出含密钥的展开结果） ----
if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
  compose=(docker compose -f "$DEPLOY_DIR/docker-compose.yml" --env-file "$env_file")
  if "${compose[@]}" config -q >"$WORK/compose.out" 2>&1; then
    fail "compose must reject an .env without VOGO_DOMAIN"
  fi
  assert_contains "$(cat "$WORK/compose.out")" "缺少 VOGO_DOMAIN"
  sed -e 's/^VOGO_DOMAIN=$/VOGO_DOMAIN=vogo.example.com/' -e 's/^ACME_EMAIL=$/ACME_EMAIL=ops@example.com/' \
    -e 's/^VOGO_IMAGE=$/VOGO_IMAGE=vogo-server:test/' "$env_file" >"$env_file.filled"
  compose=(docker compose -f "$DEPLOY_DIR/docker-compose.yml" --env-file "$env_file.filled")
  "${compose[@]}" --profile tools config -q || fail "compose config must pass with a complete .env"
  services="$("${compose[@]}" --profile tools config --services | LC_ALL=C sort | tr '\n' ' ')"
  [[ "$services" == "caddy migrate postgres redis server " ]] || fail "unexpected compose services: $services"
  if command -v jq >/dev/null 2>&1; then
    # 只取变量名，不输出值。
    env_keys() { "${compose[@]}" --profile tools config --format json | jq -r ".services.$1.environment | keys[]" | tr '\n' ' '; }
    [[ "$(env_keys server)" != *VOGO_DB_ADMIN_PASSWORD* ]] || fail "the long-running server must not receive the database superuser password"
    [[ "$(env_keys migrate)" == *VOGO_DB_ADMIN_PASSWORD* ]] || fail "migrate must receive the database superuser password"
    [[ "$("${compose[@]}" config --format json | jq -r '.services.server.environment.VOGO_TRUSTED_PROXY_CIDRS')" == "172.28.0.10/32" ]] ||
      fail "server must trust only the fixed Caddy address"
  fi
else
  printf 'SKIP: docker compose is unavailable; compose validation not run\n'
fi

# ---- 可选集成测试：真实 PostgreSQL 备份与恢复 ----
run_integration() {
  local container="$VOGO_BACKUP_IT_CONTAINER" source=vogo_deleted_test_bak target=vogo_deleted_test_bak_restore
  local database existing backup files="$WORK/it/files" query
  for database in "$source" "$target"; do
    existing="$(docker exec "$container" psql -U postgres -XAtc "SELECT count(*) FROM pg_database WHERE datname = '$database'")"
    [[ "$existing" == "0" ]] || fail "integration database $database already exists; drop it manually first"
  done
  docker exec "$container" createdb -U postgres "$source"
  IT_CREATED_DATABASES="$source $target"
  for sql in public shared; do
    docker exec -i "$container" psql -U postgres -d "$source" -X -q -v ON_ERROR_STOP=1 \
      <"$REPO_ROOT/apps/server/manifest/sql/$sql.sql" >/dev/null 2>&1 || fail "initializing $source with $sql.sql failed"
  done
  docker exec -i "$container" psql -U postgres -d "$source" -X -q -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
INSERT INTO public.tenant (id, name, schema_mode, schema_name) VALUES ('baktest', 'backup test', 'isolated', 'tenant_baktest');
SELECT public.vogo_provision_tenant_schema('tenant_baktest');
SQL
  mkdir -p "$files/upload/default/20261203" "$files/tenant-backups" "$WORK/it/backups"
  printf 'attachment\n' >"$files/upload/default/20261203/1001.txt"
  printf '{"tenant":"baktest"}\n' >"$files/tenant-backups/baktest.json"

  BACKUP_DIR="$WORK/it/backups" FILES_DIR="$files" PG_CONTAINER="$container" PG_DATABASE="$source" "$BACKUP_SCRIPT" >/dev/null
  backup="$(find "$WORK/it/backups" -mindepth 1 -maxdepth 1 -type d -name 'vogo-*' | head -1)"
  PG_CONTAINER="$container" "$RESTORE_SCRIPT" database "$backup" "$target" >/dev/null
  diff <(PG_CONTAINER="$container" "$RESTORE_SCRIPT" counts "$source") \
    <(PG_CONTAINER="$container" "$RESTORE_SCRIPT" counts "$target") || fail "row counts differ after restore"
  query="SELECT 'schema', nspname, pg_get_userbyid(nspowner), coalesce(nspacl::text, '') FROM pg_namespace WHERE nspname IN ('public', 'shared') OR nspname LIKE 'tenant\_%'
UNION ALL SELECT 'table', n.nspname || '.' || c.relname, pg_get_userbyid(c.relowner), coalesce(c.relacl::text, '') || c.relrowsecurity::text || c.relforcerowsecurity::text FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relkind IN ('r', 'S', 'v') AND (n.nspname IN ('public', 'shared') OR n.nspname LIKE 'tenant\_%')
UNION ALL SELECT 'function', p.oid::regprocedure::text, pg_get_userbyid(p.proowner), coalesce(p.proacl::text, '') || p.prosecdef::text FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname IN ('public', 'shared')
UNION ALL SELECT 'policy', schemaname || '.' || tablename || '.' || policyname, cmd, coalesce(qual, '') FROM pg_policies
UNION ALL SELECT 'database', privilege_type, coalesce(r.rolname, 'PUBLIC'), '' FROM pg_database d CROSS JOIN LATERAL aclexplode(d.datacl) a LEFT JOIN pg_roles r ON r.oid = a.grantee WHERE d.datname = current_database()
ORDER BY 1, 2, 3, 4;"
  diff <(docker exec "$container" psql -U postgres -d "$source" -XAtc "$query") \
    <(docker exec "$container" psql -U postgres -d "$target" -XAtc "$query") || fail "ownership, privileges or policies differ after restore"
  PG_CONTAINER="$container" "$RESTORE_SCRIPT" files "$backup" "$WORK/it/files-restored" >/dev/null
  diff -r "$files" "$WORK/it/files-restored" || fail "restored files differ"
  printf 'PASS: integration backup/restore on %s\n' "$container"
}

if [[ -n "${VOGO_BACKUP_IT_CONTAINER:-}" ]]; then
  run_integration
fi

printf 'PASS: deploy backup scripts and deployment templates\n'
