#!/usr/bin/env bash
# 由环境变量模板生成密钥文件：按清单生成全部必填密钥，文件权限 600，不在屏幕或日志中显示任何值。
# 站点相关变量（VOGO_DOMAIN、ACME_EMAIL、VOGO_IMAGE、VOGO_MEMBER_LOGIN_ORIGIN 等）保持为空，生成后手工填写。
#
# 同时在数据目录的 master-keys/ 下生成第一把本地主密钥（权限 700/600），供后台「加密主密钥」选本地模式时使用；
# 目录里已有主密钥文件时不再生成。用外部 KMS 的部署可以删掉这个文件。
#
# 用法：./init-env.sh [输出文件] [模板] [主密钥目录]
#   Docker Compose 部署：./init-env.sh          模板 .env.example，输出到本目录的 .env，主密钥在 ./data/server/master-keys/
#                                                （compose 把 ./data/server 挂成容器里的数据目录 /data/vogo）
#   物理机部署：./init-env.sh /etc/vogo/vogo.env systemd/vogo.env.example   主密钥在 /data/vogo/master-keys/
# 输出文件已存在时拒绝覆盖。

set -euo pipefail
umask 077

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
OUTPUT_FILE="${1:-$SCRIPT_DIR/.env}"
EXAMPLE_FILE="${2:-$SCRIPT_DIR/.env.example}"
if [[ "$OUTPUT_FILE" == "$SCRIPT_DIR/.env" ]]; then
  KEY_DIR="${3:-$SCRIPT_DIR/data/server/master-keys}"
else
  KEY_DIR="${3:-/data/vogo/master-keys}"
fi
# 必填密钥及其随机字节数（openssl rand -hex N 输出 2N 个十六进制字符）：
#   32 → 64 字符：签名密钥，要求 ≥32 字节
#   24 → 48 字符：数据库与 Redis 密码
readonly REQUIRED_SECRETS='VOGO_JWT_ACCESS_SECRET:32 VOGO_JWT_MEMBER_ACCESS_SECRET:32 VOGO_OPENAPI_CREDENTIAL_SECRET:32
VOGO_DB_PASSWORD:24 VOGO_DB_DDL_PASSWORD:24 VOGO_DB_ADMIN_PASSWORD:24 VOGO_REDIS_PASSWORD:24'

die() {
  printf 'init-env: %s\n' "$*" >&2
  exit 1
}

secret_bytes() {
  local entry
  for entry in $REQUIRED_SECRETS; do
    if [[ "${entry%%:*}" == "$1" ]]; then
      printf '%s\n' "${entry#*:}"
      return
    fi
  done
  printf '0\n'
}

# create_master_key 在主密钥目录里生成一把本地主密钥：文件名是指纹（SHA-256 前 8 字节的十六进制），内容是 base64 的 32 字节。
create_master_key() {
  local dir="$1" key fingerprint
  if [[ -d "$dir" ]] && compgen -G "$dir/*" >/dev/null; then
    printf '主密钥目录 %s 已有文件，不再生成。\n' "$dir"
    return
  fi
  mkdir -p -- "$dir"
  chmod 700 "$dir"
  key="$(openssl rand -base64 32)"
  fingerprint="$(printf '%s' "$key" | openssl base64 -d -A | openssl dgst -sha256 -binary | head -c 8 | od -An -tx1 | tr -d ' \n')"
  printf '%s\n' "$key" >"$dir/$fingerprint.key"
  chmod 600 "$dir/$fingerprint.key"
  printf '已生成本地主密钥 %s（指纹 %s）。在后台「系统管理 → 系统配置 → 加密主密钥」选本地模式、选这个指纹后生效。\n' "$dir/$fingerprint.key" "$fingerprint"
}

main() {
  local temp line name bytes generated=0 expected=0 entry
  local pattern='^([A-Z0-9_]+)=$'
  command -v openssl >/dev/null 2>&1 || die "缺少 openssl"
  [[ -r "$EXAMPLE_FILE" ]] || die "找不到 $EXAMPLE_FILE"
  [[ ! -e "$OUTPUT_FILE" ]] || die "$OUTPUT_FILE 已存在，拒绝覆盖（已部署环境更换密钥会导致已加密数据无法解密，见 README.md）"
  for entry in $REQUIRED_SECRETS; do
    expected=$((expected + 1))
  done

  temp="$(mktemp "$OUTPUT_FILE.XXXXXX")"
  trap 'rm -f -- "$temp"' EXIT
  while IFS= read -r line || [[ -n "$line" ]]; do
    if [[ "$line" =~ $pattern ]]; then
      name="${BASH_REMATCH[1]}"
      bytes="$(secret_bytes "$name")"
      if ((bytes > 0)); then
        printf '%s=%s\n' "$name" "$(openssl rand -hex "$bytes")" >>"$temp"
        generated=$((generated + 1))
        continue
      fi
    fi
    printf '%s\n' "$line" >>"$temp"
  done <"$EXAMPLE_FILE"
  ((generated == expected)) || die "$EXAMPLE_FILE 中只找到 $generated/$expected 个必填密钥，模板与本脚本不一致"

  chmod 600 "$temp"
  mv -f -- "$temp" "$OUTPUT_FILE"
  trap - EXIT
  printf '已生成 %s（权限 600），包含 %s 个随机密钥。\n' "$OUTPUT_FILE" "$generated"
  printf '还需手工填写模板「站点」一节的变量（Docker：VOGO_DOMAIN、ACME_EMAIL、VOGO_IMAGE；物理机：VOGO_MEMBER_LOGIN_ORIGIN），以及按需填写的可选项。\n'
  create_master_key "$KEY_DIR"
  printf '把这份文件和主密钥目录另存到密码管理器或离线介质：丢失本地主密钥后，用它加密的数据无法解密。\n'
  printf '数据目录（含主密钥目录）要属于运行服务的账号（Docker 镜像是 uid 10001，物理机是 vogo），见 README.md「准备目录」。\n'
}

main "$@"
