#!/usr/bin/env bash
# Vogo 整库备份：pg_dump -Fc 导出数据库，打包 Server 的本地附件和租户备份目录，再按保留策略清理旧备份。
#
# 用法：
#   vogo-backup.sh                 备份一次；成功后按保留策略清理
#   vogo-backup.sh prune           只按保留策略清理，不备份
#   vogo-backup.sh prune --dry-run 只列出会保留、会删除的备份，不删除
#
# 参数（环境变量；systemd 定时任务从 /etc/vogo/backup.env 读取）：
#   BACKUP_DIR     必填。备份根目录，建议在另一块磁盘或网络存储上。
#   FILES_DIR      备份时必填。宿主机 Server 数据目录：物理机部署为 /data/vogo，Docker 部署为 ${VOGO_DATA_DIR}/server。
#   FILES_SUBDIRS  FILES_DIR 下要打包的子目录，空格分隔，默认 "upload backups"（附件和租户备份）。
#                  不含 master-keys/：本地主密钥另外离线保存，不和数据库备份放在一起。
#   PG_CONTAINER   默认为空：PostgreSQL 装在宿主机上（物理机部署），在宿主机上执行 pg_dump。
#                  Docker Compose 部署设为 PostgreSQL 容器名 vogo-postgres-1（compose 项目 vogo 的 postgres 服务）。
#   PG_OS_USER     PG_CONTAINER 为空时执行 pg_dump 的操作系统用户，默认 postgres（需要以 root 运行本脚本）。
#   PG_DATABASE    要备份的库，默认 vogo。
#   PG_USER        执行 pg_dump 的数据库用户，默认 postgres（本地套接字，无需密码）。
#   KEEP_DAILY     每日备份保留几个日期，默认 7，至少 1。
#   KEEP_WEEKLY    另外保留几个周备份，默认 4，可为 0。
#   LOG_FILE       日志文件，默认 $BACKUP_DIR/vogo-backup.log。
#
# 每份备份是 $BACKUP_DIR/vogo-YYYYMMDD-HHMMSS/ 目录，含 db.dump、files.tar.gz、database-acl.tsv、
# MANIFEST、SHA256SUMS。先写入 .partial-vogo-... 临时目录，全部成功后才改名，所以名字合规的目录都是完整备份。
#
# 保留策略（只看目录名里的日期，不看文件修改时间；只在本次备份成功后执行）：
#   每日：按日期从新到旧取 KEEP_DAILY 个有备份的日期，每个日期保留当天最新的一份。
#   每周：以最新一份备份所在的 ISO 周（周一至周日）为当前周，取它之前 KEEP_WEEKLY 个有备份的周，
#         每周保留该周最新的一份（每天 03:00 备份时就是周日那份）。
#   其余名字合规的备份删除；名字不合规的文件和目录（包括人工改名留存的备份）从不删除。

set -euo pipefail
umask 077

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=vogo-backup-lib.sh
. "$SCRIPT_DIR/vogo-backup-lib.sh"

# 没有设置时表示宿主机上的 PostgreSQL；Docker Compose 部署设为容器名。
PG_CONTAINER="${PG_CONTAINER:-}"
PG_OS_USER="${PG_OS_USER:-postgres}"
PG_DATABASE="${PG_DATABASE:-vogo}"
PG_USER="${PG_USER:-postgres}"
FILES_SUBDIRS="${FILES_SUBDIRS:-upload backups}"
KEEP_DAILY="${KEEP_DAILY:-7}"
KEEP_WEEKLY="${KEEP_WEEKLY:-4}"
FILES_SUBDIR_LIST=()
LOCK_DIR=""
CURRENT_WORK=""
PRUNE_FAILURES=0

usage() {
  sed -n '2,8p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

cleanup() {
  local status=$?
  if [[ -n "$CURRENT_WORK" && -d "$CURRENT_WORK" ]]; then
    remove_backup_dir "$CURRENT_WORK" || true
  fi
  if [[ -n "$LOCK_DIR" ]]; then
    rm -f -- "$LOCK_DIR/pid"
    rmdir -- "$LOCK_DIR" 2>/dev/null || true
  fi
  if ((status != 0)); then
    log ERROR "失败退出（状态 $status），本次没有删除任何旧备份" >&2
  fi
  return "$status"
}

prepare() {
  [[ -n "${BACKUP_DIR:-}" ]] || die "必须设置 BACKUP_DIR"
  [[ -d "$BACKUP_DIR" && -w "$BACKUP_DIR" ]] || die "BACKUP_DIR 不存在或不可写：$BACKUP_DIR"
  BACKUP_DIR="$(cd -- "$BACKUP_DIR" && pwd)"
  require_positive_integer KEEP_DAILY "$KEEP_DAILY" 1
  require_positive_integer KEEP_WEEKLY "$KEEP_WEEKLY" 0
  start_log_file "${LOG_FILE:-$BACKUP_DIR/vogo-backup.log}"
  acquire_lock "$BACKUP_DIR/.vogo-backup.lock"
  trap cleanup EXIT
  remove_stale_partials
}

# 用 mkdir 做互斥锁（各平台都是原子操作）。持锁进程已不存在（被强制结束）时接管，避免之后每天都失败。
acquire_lock() {
  local lock="$1" holder=""
  if ! mkdir -- "$lock" 2>/dev/null; then
    holder="$(cat -- "$lock/pid" 2>/dev/null || true)"
    if [[ "$holder" =~ ^[0-9]+$ ]] && ! kill -0 "$holder" 2>/dev/null; then
      warn "接管已退出进程 $holder 留下的锁 $lock"
      rm -f -- "$lock/pid"
      rmdir -- "$lock" 2>/dev/null || die "无法清理旧锁 $lock，请人工检查"
      mkdir -- "$lock" 2>/dev/null || die "另一个备份或清理刚刚开始运行，本次退出"
    else
      die "另一个备份或清理正在运行（锁 $lock，进程 ${holder:-未知}）；确认没有在运行后删除该目录再重试"
    fi
  fi
  LOCK_DIR="$lock"
  printf '%s\n' "$$" >"$LOCK_DIR/pid"
}

# 持有锁时残留的 .partial-vogo-* 只可能来自中断的旧任务。
remove_stale_partials() {
  local path base
  for path in "$BACKUP_DIR"/.partial-vogo-*; do
    [[ -d "$path" ]] || continue
    base="${path##*/}"
    [[ "${base#.partial-}" =~ $VOGO_BACKUP_NAME_RE ]] || continue
    warn "清理中断的旧任务留下的临时目录 $base"
    remove_backup_dir "$path" || PRUNE_FAILURES=$((PRUNE_FAILURES + 1))
  done
}

is_gnu_tar() {
  tar --version 2>/dev/null | grep -q 'GNU tar'
}

# 在导出数据库之前检查附件目录，配置错误时尽早失败。
validate_files_dir() {
  local subdir
  [[ -n "${FILES_DIR:-}" ]] || die "必须设置 FILES_DIR（宿主机 Server 数据目录，含 ${FILES_SUBDIRS}）"
  [[ -d "$FILES_DIR" ]] || die "FILES_DIR 不存在：$FILES_DIR"
  FILES_DIR="$(cd -- "$FILES_DIR" && pwd)"
  read -r -a FILES_SUBDIR_LIST <<<"$FILES_SUBDIRS"
  ((${#FILES_SUBDIR_LIST[@]} > 0)) || die "FILES_SUBDIRS 不能为空"
  for subdir in "${FILES_SUBDIR_LIST[@]}"; do
    [[ "$subdir" =~ ^[A-Za-z0-9._-]+$ && "$subdir" != "." && "$subdir" != ".." ]] || die "FILES_SUBDIRS 只能是 FILES_DIR 下的直接子目录名：$subdir"
    [[ -d "$FILES_DIR/$subdir" ]] || die "附件目录不存在：$FILES_DIR/$subdir"
  done
}

archive_files() {
  local output="$1" rc=0
  info "打包附件目录 $FILES_DIR（${FILES_SUBDIR_LIST[*]}）"
  tar --numeric-owner -C "$FILES_DIR" -czf "$output" "${FILES_SUBDIR_LIST[@]}" || rc=$?
  if ((rc == 1)) && is_gnu_tar; then
    warn "打包期间有文件被修改（GNU tar 退出码 1）；数据库先于附件导出，已有记录引用的文件都已打包"
  elif ((rc != 0)); then
    die "打包附件失败（tar 退出码 $rc）"
  fi
}

dump_database() {
  local work="$1" toc entries version
  info "导出数据库 $PG_DATABASE（$(pg_location)）"
  pg_exec pg_dump -U "$PG_USER" -d "$PG_DATABASE" --no-password -Fc </dev/null >"$work/db.dump"
  toc="$(pg_exec pg_restore --list <"$work/db.dump")" || die "导出的转储文件无法读取目录"
  entries="$(printf '%s\n' "$toc" | grep -c ' TABLE DATA ' || true)"
  ((entries > 0)) || die "转储里没有任何表数据，拒绝把它当作备份"
  # 库级权限（CONNECT/CREATE/TEMPORARY 授权）不在 pg_dump 的库内容里，单独记录供恢复时重放。
  pg_query "$PG_DATABASE" >"$work/database-acl.tsv" <<'SQL'
SELECT CASE WHEN acl.grantee = 0 THEN 'PUBLIC' ELSE grantee.rolname END, acl.privilege_type
  FROM pg_catalog.pg_database db
 CROSS JOIN LATERAL aclexplode(db.datacl) acl
  LEFT JOIN pg_catalog.pg_roles grantee ON grantee.oid = acl.grantee
 WHERE db.datname = current_database()
 ORDER BY 1, 2;
SQL
  version="$(printf 'SHOW server_version;\n' | pg_query "$PG_DATABASE")"
  DUMP_TABLE_DATA_ENTRIES="$entries"
  PG_SERVER_VERSION="$version"
}

run_backup() {
  local name work final
  validate_files_dir
  require_pg_identifier PG_DATABASE "$PG_DATABASE"
  require_postgres

  name="vogo-$(date '+%Y%m%d-%H%M%S')"
  final="$BACKUP_DIR/$name"
  work="$BACKUP_DIR/.partial-$name"
  [[ ! -e "$final" && ! -e "$work" ]] || die "备份 $name 已存在，稍后重试"
  mkdir -- "$work"
  CURRENT_WORK="$work"

  # 先导出数据库再打包附件：上传先写文件再写记录，数据库里引用的文件在打包时都已存在。
  dump_database "$work"
  archive_files "$work/files.tar.gz"
  {
    printf 'format=vogo-backup-v1\n'
    printf 'created_at=%s\n' "$(date '+%Y-%m-%dT%H:%M:%S%z')"
    printf 'database=%s\n' "$PG_DATABASE"
    printf 'pg_server_version=%s\n' "$PG_SERVER_VERSION"
    printf 'table_data_entries=%s\n' "$DUMP_TABLE_DATA_ENTRIES"
    printf 'files_dir=%s\n' "$FILES_DIR"
    printf 'files_subdirs=%s\n' "$FILES_SUBDIRS"
    printf 'db_dump_bytes=%s\n' "$(file_size "$work/db.dump")"
    printf 'files_archive_bytes=%s\n' "$(file_size "$work/files.tar.gz")"
  } >"$work/MANIFEST"
  (cd "$work" && sha256_write db.dump files.tar.gz database-acl.tsv MANIFEST >SHA256SUMS)
  mv -- "$work" "$final"
  CURRENT_WORK=""
  info "备份完成：$final（数据库 $(file_size "$final/db.dump") 字节，$DUMP_TABLE_DATA_ENTRIES 张表；附件包 $(file_size "$final/files.tar.gz") 字节）"
}

# 输出 YYYYMMDD 对应的 ISO 周（如 2026-49）；不是有效日期时返回 1。
iso_week() {
  local ymd="$1" parsed
  if date --version >/dev/null 2>&1; then
    parsed="$(date -d "$ymd" '+%Y%m%d %G-%V' 2>/dev/null)" || return 1
  else
    parsed="$(date -j -f '%Y%m%d' "$ymd" '+%Y%m%d %G-%V' 2>/dev/null)" || return 1
  fi
  [[ "${parsed%% *}" == "$ymd" ]] || return 1
  printf '%s\n' "${parsed#* }"
}

prune() {
  local dry_run="$1" path name day week ref_week daily=0 weekly=0
  local keep=" " seen_days=" " seen_weeks=" "
  local -a names=() weeks=()
  while IFS= read -r path; do
    name="${path##*/}"
    [[ "$name" =~ $VOGO_BACKUP_NAME_RE ]] || continue
    if ! week="$(iso_week "${name:5:8}")"; then
      warn "$name 的日期无效，不参与保留计算，也不会被删除"
      continue
    fi
    names+=("$name")
    weeks+=("$week")
  done < <(find "$BACKUP_DIR" -mindepth 1 -maxdepth 1 -type d -name 'vogo-*' -print | LC_ALL=C sort -r)
  if ((${#names[@]} == 0)); then
    info "没有可清理的备份"
    return 0
  fi

  local i
  for ((i = 0; i < ${#names[@]} && daily < KEEP_DAILY; i++)); do
    day="${names[i]:5:8}"
    case "$seen_days" in *" $day "*) continue ;; esac
    seen_days="$seen_days$day "
    keep="$keep${names[i]} "
    daily=$((daily + 1))
  done
  ref_week="${weeks[0]}"
  for ((i = 0; i < ${#names[@]} && weekly < KEEP_WEEKLY; i++)); do
    week="${weeks[i]}"
    [[ "$week" < "$ref_week" ]] || continue
    case "$seen_weeks" in *" $week "*) continue ;; esac
    seen_weeks="$seen_weeks$week "
    keep="$keep${names[i]} "
    weekly=$((weekly + 1))
  done

  info "保留策略：$daily 个日期的每日备份 + 当前周（$ref_week）之前 $weekly 个周备份"
  for name in "${names[@]}"; do
    case "$keep" in
      *" $name "*) info "保留 $name" ;;
      *)
        if [[ "$dry_run" == true ]]; then
          info "将删除 $name（--dry-run，未删除）"
        else
          info "删除 $name"
          remove_backup_dir "$BACKUP_DIR/$name" || PRUNE_FAILURES=$((PRUNE_FAILURES + 1))
        fi
        ;;
    esac
  done
}

finish() {
  ((PRUNE_FAILURES == 0)) || die "$PRUNE_FAILURES 个目录未能完整删除，见上方告警"
}

main() {
  local command="${1:-backup}" dry_run=false
  case "$command" in
    backup)
      [[ $# -le 1 ]] || die "backup 不接受参数"
      prepare
      run_backup
      prune false
      finish
      ;;
    prune)
      [[ $# -le 2 ]] || die "用法：vogo-backup.sh prune [--dry-run]"
      if [[ $# -eq 2 ]]; then
        [[ "$2" == "--dry-run" ]] || die "用法：vogo-backup.sh prune [--dry-run]"
        dry_run=true
      fi
      prepare
      prune "$dry_run"
      finish
      ;;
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
