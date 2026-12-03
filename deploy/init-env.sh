#!/usr/bin/env bash
# 由环境变量模板生成密钥文件：按清单生成全部必填密钥，文件权限 600，不在屏幕或日志中显示任何值。
# 站点相关变量（VOGO_DOMAIN、ACME_EMAIL、VOGO_IMAGE、VOGO_MEMBER_LOGIN_ORIGIN 等）保持为空，生成后手工填写。
#
# 用法：./init-env.sh [输出文件] [模板]
#   Docker Compose 部署：./init-env.sh                     模板 .env.example，输出到本目录的 .env
#   物理机部署：./init-env.sh /etc/vogo/vogo.env systemd/vogo.env.example
# 输出文件已存在时拒绝覆盖。

set -euo pipefail
umask 077

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
OUTPUT_FILE="${1:-$SCRIPT_DIR/.env}"
EXAMPLE_FILE="${2:-$SCRIPT_DIR/.env.example}"
# 必填密钥及其随机字节数（openssl rand -hex N 输出 2N 个十六进制字符）：
#   32 → 64 字符：签名与哈希密钥，要求 ≥32 字节（身份哈希密钥 32–128 字节）
#   16 → 32 字符：AES Key，要求恰好 16/24/32 字节，这里用 32 字节
#   24 → 48 字符：数据库与 Redis 密码
readonly REQUIRED_SECRETS='VOGO_JWT_ACCESS_SECRET:32 VOGO_JWT_MEMBER_ACCESS_SECRET:32 VOGO_OPENAPI_CREDENTIAL_SECRET:32
VOGO_MEMBER_IDENTITY_HASH_KEY:32 VOGO_PAYMENT_CONFIG_AES_KEY:16 VOGO_CONFIG_CENTER_AES_KEY:16 VOGO_JOB_CENTER_AES_KEY:16
VOGO_AGENT_MANAGER_AES_KEY:16 VOGO_ACCOUNT_MFA_AES_KEY:16 VOGO_DB_PASSWORD:24 VOGO_DB_DDL_PASSWORD:24 VOGO_DB_ADMIN_PASSWORD:24
VOGO_REDIS_PASSWORD:24'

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
  printf '把这份文件另存到密码管理器或离线介质：丢失其中的 AES 密钥后，数据库备份里的加密配置无法解密。\n'
}

main "$@"
