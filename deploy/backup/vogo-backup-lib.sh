#!/usr/bin/env bash
# vogo-backup.sh 与 vogo-restore.sh 共用的函数，由它们 source，不单独执行。
# 兼容 bash 3.2（macOS 自带）与 GNU/BSD 工具，便于在开发机上测试；生产宿主机为 Linux。
# 这里的函数都不接触数据库密码：pg_dump、pg_restore、psql 经本地套接字以 postgres 身份执行，
# 位置由 PG_CONTAINER 决定（见 pg_exec）：Docker Compose 部署在 PostgreSQL 容器内，物理机部署在宿主机上。

# 备份目录命名：vogo-YYYYMMDD-HHMMSS（宿主机本地时间）。保留策略只认这个格式，其他文件和目录一律不碰。
readonly VOGO_BACKUP_NAME_RE='^vogo-[0-9]{8}-[0-9]{6}$'
# 一份备份目录里由脚本写入的全部文件；删除旧备份时只删这些文件，目录里有其他文件就保留目录并告警。
readonly VOGO_BACKUP_FILES='db.dump files.tar.gz database-acl.tsv MANIFEST SHA256SUMS'
# PostgreSQL 库名、角色名只接受小写标识符，拼进 SQL 前先用它校验。
readonly VOGO_PG_IDENTIFIER_RE='^[a-z_][a-z0-9_]{0,62}$'

log() {
  local level="$1"
  shift
  printf '%s [%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$level" "$*"
}

info() { log INFO "$*"; }
warn() { log WARN "$*"; }

die() {
  log ERROR "$*" >&2
  exit 1
}

# 之后的标准输出和标准错误同时追加到日志文件。
start_log_file() {
  local file="$1"
  touch "$file" 2>/dev/null || die "无法写入日志文件 $file（可用 LOG_FILE 指定其他位置）"
  exec > >(tee -a "$file") 2>&1
}

require_command() {
  command -v "$1" >/dev/null 2>&1 || die "缺少命令 $1"
}

require_positive_integer() {
  local name="$1" value="$2" minimum="$3"
  [[ "$value" =~ ^[0-9]+$ ]] || die "$name 必须是整数，当前为 '$value'"
  ((10#$value >= minimum)) || die "$name 不能小于 $minimum，当前为 $value"
}

require_pg_identifier() {
  local label="$1" value="$2"
  [[ "$value" =~ $VOGO_PG_IDENTIFIER_RE ]] || die "$label '$value' 无效：只允许小写字母、数字和下划线，且不以数字开头"
}

require_running_container() {
  local container="$1" running
  require_command docker
  running="$(docker inspect -f '{{.State.Running}}' "$container" 2>/dev/null || true)"
  [[ "$running" == "true" ]] || die "容器 $container 不存在或未运行（PG_CONTAINER 指定容器名，docker ps 查看）"
}

# 执行 PostgreSQL 客户端命令，标准输入原样交给它。PG_CONTAINER 非空时在该容器内执行（Docker Compose 部署）；
# 为空时在宿主机上以操作系统用户 PG_OS_USER（默认 postgres）执行（物理机部署，peer 认证，不需要密码）。
pg_exec() {
  if [[ -n "${PG_CONTAINER:-}" ]]; then
    docker exec -i "$PG_CONTAINER" "$@"
  else
    runuser -u "${PG_OS_USER:-postgres}" -- "$@"
  fi
}

# pg_exec 的执行位置，写日志用。
pg_location() {
  if [[ -n "${PG_CONTAINER:-}" ]]; then
    printf '容器 %s' "$PG_CONTAINER"
  else
    printf '宿主机，用户 %s' "${PG_OS_USER:-postgres}"
  fi
}

# 确认 pg_exec 能执行：容器在运行，或宿主机上有 runuser、PostgreSQL 客户端命令和 PG_OS_USER 用户。
require_postgres() {
  local command
  if [[ -n "${PG_CONTAINER:-}" ]]; then
    require_running_container "$PG_CONTAINER"
    return
  fi
  for command in runuser psql pg_dump pg_restore; do
    require_command "$command"
  done
  id -u "${PG_OS_USER:-postgres}" >/dev/null 2>&1 ||
    die "操作系统用户 ${PG_OS_USER:-postgres} 不存在（PG_CONTAINER 为空时在宿主机上以 PG_OS_USER 执行 pg_dump）"
}

# 执行 psql；SQL 从标准输入读入，输出为无表头、制表符分隔的纯文本。
pg_query() {
  local database="$1"
  pg_exec psql -X -q -A -t -F "$(printf '\t')" -v ON_ERROR_STOP=1 -U "$PG_USER" -d "$database"
}

sha256_write() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$@"
  else
    shasum -a 256 "$@"
  fi
}

sha256_check() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum -c "$1"
  else
    shasum -a 256 -c "$1"
  fi
}

file_size() {
  wc -c <"$1" | tr -d ' '
}

# 校验一份备份的完整性：必需文件都在，且与 SHA256SUMS 一致。
verify_backup_dir() {
  local dir="$1" name
  [[ -d "$dir" ]] || die "备份目录不存在：$dir"
  for name in db.dump database-acl.tsv MANIFEST SHA256SUMS; do
    [[ -f "$dir/$name" ]] || die "备份不完整，缺少 $dir/$name"
  done
  info "校验 $dir 的 SHA256"
  (cd "$dir" && sha256_check SHA256SUMS >/dev/null) || die "$dir 的文件与 SHA256SUMS 不一致，备份已损坏或被改动"
}

# 删除一份由本脚本创建的备份目录：只删已知文件名，再删空目录；目录里还有其他文件就保留并返回 1。
remove_backup_dir() {
  local dir="$1" name
  for name in $VOGO_BACKUP_FILES; do
    rm -f -- "$dir/$name"
  done
  if ! rmdir -- "$dir" 2>/dev/null; then
    warn "$dir 中有不是备份脚本写入的文件，已删除备份文件但保留目录，请人工检查"
    return 1
  fi
}
