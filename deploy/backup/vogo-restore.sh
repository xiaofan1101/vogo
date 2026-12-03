#!/usr/bin/env bash
# Vogo 备份恢复。只往新库、空库或空目录里恢复，从不覆盖已有数据；正式切换由操作者按 README.md 手工完成。
#
# 用法：
#   vogo-restore.sh database <备份目录> <目标库名>   恢复数据库到新库（不存在则创建；已存在必须是空库）
#   vogo-restore.sh files <备份目录> <目标目录>      解开附件包到新目录（不存在或为空）
#   vogo-restore.sh counts <库名>                    逐表输出「schema.表名<TAB>行数」，用于核对两个库
#
# 参数（环境变量）：
#   PG_CONTAINER  PostgreSQL 容器名，默认 vogo-postgres-1；设为空（PG_CONTAINER=）表示 PostgreSQL 装在宿主机上。
#   PG_OS_USER    PG_CONTAINER 为空时执行 pg_restore 等命令的操作系统用户，默认 postgres（需要以 root 运行）。
#   PG_USER       执行恢复的数据库超级用户，默认 postgres（本地套接字，无需密码）。
#   LOG_FILE      database、files 的日志文件，默认写在备份目录的上一级：<备份根目录>/vogo-restore.log。
#
# 恢复数据库前，目标 PostgreSQL 中必须已有备份里用到的角色（vogo_app、vogo_ddl、vogo_schema_owner）。
# 新环境先按 README.md 执行一次 migrate（Docker 部署：docker compose run --rm migrate；物理机部署见「物理机部署」）
# 创建角色并设置密码，再恢复到另一个库名后切换。

set -euo pipefail
umask 077

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=vogo-backup-lib.sh
. "$SCRIPT_DIR/vogo-backup-lib.sh"

# 没有设置时用 Docker 默认容器名；显式设为空表示宿主机上的 PostgreSQL。
PG_CONTAINER="${PG_CONTAINER-vogo-postgres-1}"
PG_OS_USER="${PG_OS_USER:-postgres}"
PG_USER="${PG_USER:-postgres}"
CREATED_DATABASE=""

usage() {
  sed -n '2,9p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

resolve_backup_dir() {
  local dir="$1"
  [[ -d "$dir" ]] || die "备份目录不存在：$dir"
  (cd -- "$dir" && pwd)
}

start_restore_log() {
  local backup_dir="$1"
  start_log_file "${LOG_FILE:-$(dirname -- "$backup_dir")/vogo-restore.log}"
}

drop_created_database() {
  local status=$?
  if ((status != 0)) && [[ -n "$CREATED_DATABASE" ]]; then
    # 只删除本次创建、且恢复事务已回滚的空库。
    warn "恢复失败，删除本次创建的空库 $CREATED_DATABASE"
    pg_exec dropdb -U "$PG_USER" --no-password "$CREATED_DATABASE" </dev/null || warn "删除 $CREATED_DATABASE 失败，请人工检查"
  fi
  return "$status"
}

database_exists() {
  local result
  result="$(printf "SELECT 1 FROM pg_catalog.pg_database WHERE datname = '%s';\n" "$1" | pg_query postgres)"
  [[ "$result" == "1" ]]
}

# 库里有无用户对象：表、视图、序列、函数，或 public 以外的非系统 schema。
database_object_count() {
  pg_query "$1" <<'SQL'
SELECT (SELECT count(*) FROM pg_catalog.pg_class c
          JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
         WHERE n.nspname NOT IN ('pg_catalog', 'information_schema')
           AND n.nspname NOT LIKE 'pg\_toast%' AND n.nspname NOT LIKE 'pg\_temp%')
     + (SELECT count(*) FROM pg_catalog.pg_proc p
          JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
         WHERE n.nspname NOT IN ('pg_catalog', 'information_schema'))
     + (SELECT count(*) FROM pg_catalog.pg_namespace n
         WHERE n.nspname NOT IN ('public', 'pg_catalog', 'information_schema')
           AND n.nspname NOT LIKE 'pg\_toast%' AND n.nspname NOT LIKE 'pg\_temp%');
SQL
}

prepare_target_database() {
  local target="$1" objects
  if database_exists "$target"; then
    objects="$(database_object_count "$target")"
    [[ "$objects" == "0" ]] || die "目标库 $target 已存在且有 $objects 个对象，拒绝覆盖；换一个新库名"
    info "目标库 $target 已存在且为空，恢复到其中"
    return
  fi
  info "创建目标库 $target"
  pg_exec createdb -U "$PG_USER" --no-password "$target" </dev/null
  CREATED_DATABASE="$target"
}

# 按备份时记录的库级授权重建目标库的 ACL（pg_dump 不含 GRANT ... ON DATABASE）。
apply_database_acl() {
  local target="$1" acl_file="$2" grantee privilege sql
  if [[ ! -s "$acl_file" ]]; then
    info "源库使用默认库级权限，无需重放"
    return
  fi
  sql="REVOKE ALL ON DATABASE \"$target\" FROM PUBLIC;"
  while IFS="$(printf '\t')" read -r grantee privilege; do
    case "$privilege" in
      CONNECT | CREATE | TEMPORARY) ;;
      *) die "database-acl.tsv 含未知权限：$privilege" ;;
    esac
    if [[ "$grantee" == "PUBLIC" ]]; then
      sql="$sql GRANT $privilege ON DATABASE \"$target\" TO PUBLIC;"
    else
      require_pg_identifier "database-acl.tsv 中的角色" "$grantee"
      sql="$sql GRANT $privilege ON DATABASE \"$target\" TO \"$grantee\";"
    fi
  done <"$acl_file"
  info "重放库级授权"
  printf '%s\n' "$sql" | pg_query postgres >/dev/null
}

table_count() {
  pg_query "$1" <<'SQL'
SELECT count(*) FROM pg_catalog.pg_class c
  JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
 WHERE c.relkind = 'r'
   AND n.nspname NOT IN ('pg_catalog', 'information_schema')
   AND n.nspname NOT LIKE 'pg\_toast%';
SQL
}

# 恢复后的表数应等于转储里的 TABLE DATA 条目数（每张普通表一条，含空表）。
check_restored_tables() {
  local target="$1" manifest="$2" expected actual
  expected="$(sed -n 's/^table_data_entries=//p' "$manifest")"
  actual="$(table_count "$target")"
  if [[ -n "$expected" && "$expected" != "$actual" ]]; then
    die "恢复后有 $actual 张表，备份记录为 $expected 张"
  fi
  info "表数量核对通过：$actual 张"
}

restore_database() {
  local backup_dir target
  [[ $# -eq 2 ]] || die "用法：vogo-restore.sh database <备份目录> <目标库名>"
  backup_dir="$(resolve_backup_dir "$1")"
  target="$2"
  start_restore_log "$backup_dir"
  require_pg_identifier 目标库名 "$target"
  require_postgres
  verify_backup_dir "$backup_dir"
  info "备份信息：$(tr '\n' ' ' <"$backup_dir/MANIFEST")"

  trap drop_created_database EXIT
  prepare_target_database "$target"
  info "恢复数据库到 $target（单事务，任何错误整体回滚）"
  if ! pg_exec pg_restore -U "$PG_USER" --no-password -d "$target" \
    --single-transaction --exit-on-error <"$backup_dir/db.dump"; then
    die "pg_restore 失败。若提示 role ... does not exist，先在该环境执行一次 migrate 创建数据库角色（见 README.md）"
  fi
  apply_database_acl "$target" "$backup_dir/database-acl.tsv"
  check_restored_tables "$target" "$backup_dir/MANIFEST"
  CREATED_DATABASE=""
  trap - EXIT
  info "数据库恢复完成：$target。用 vogo-restore.sh counts 核对行数，切换步骤见 README.md"
}

restore_files() {
  local backup_dir target
  [[ $# -eq 2 ]] || die "用法：vogo-restore.sh files <备份目录> <目标目录>"
  backup_dir="$(resolve_backup_dir "$1")"
  target="$2"
  start_restore_log "$backup_dir"
  verify_backup_dir "$backup_dir"
  [[ -f "$backup_dir/files.tar.gz" ]] || die "备份不完整，缺少 $backup_dir/files.tar.gz"
  if [[ -e "$target" ]]; then
    [[ -d "$target" ]] || die "目标 $target 已存在且不是目录"
    [[ -z "$(ls -A -- "$target")" ]] || die "目标目录 $target 不为空，拒绝覆盖；换一个新目录"
  else
    mkdir -p -- "$target"
  fi
  info "解开附件包到 $target"
  tar --numeric-owner -xzf "$backup_dir/files.tar.gz" -C "$target"
  info "附件恢复完成：$(find "$target" -type f | wc -l | tr -d ' ') 个文件。以 root 解包时保留原属主（Docker 部署为 uid 10001，物理机部署为 vogo 用户）；否则需 chown -R 改回"
}

table_counts() {
  [[ $# -eq 1 ]] || die "用法：vogo-restore.sh counts <库名>"
  require_pg_identifier 库名 "$1"
  require_postgres
  database_exists "$1" || die "库 $1 不存在"
  # 超级用户不受行级安全策略限制，统计的是全部行。
  pg_query "$1" <<'SQL'
SELECT format('SELECT %L, count(*) FROM %I.%I', n.nspname || '.' || c.relname, n.nspname, c.relname)
  FROM pg_catalog.pg_class c
  JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
 WHERE c.relkind = 'r'
   AND n.nspname NOT IN ('pg_catalog', 'information_schema')
   AND n.nspname NOT LIKE 'pg\_toast%'
 ORDER BY n.nspname, c.relname
\gexec
SQL
}

main() {
  local command="${1:-}"
  [[ $# -gt 0 ]] && shift
  case "$command" in
    database) restore_database "$@" ;;
    files) restore_files "$@" ;;
    counts) table_counts "$@" ;;
    -h | --help | help)
      usage
      ;;
    *)
      usage >&2
      exit 2
      ;;
  esac
}

main "$@"
