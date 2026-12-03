#!/usr/bin/env bash
# Vogo 外部健康探测，由 vogo-healthcheck.timer 每分钟触发一次（vogo-healthcheck.service）。
#
# 为什么要在 Server 之外探测：后台内置的告警跑在 Server 进程里，Server 退出、卡死或数据库不可用时，
# 它自己发不出告警。这个脚本独立运行，请求就绪检查 GET /api/v1/health（数据库或 Redis 不可用时返回 503），
# 连续失败达到 FAILURE_THRESHOLD 次就执行运维配置的 ALERT_COMMAND（例如用 curl 调用告警 webhook）。
#
# 规则：
#   - 返回 200 算成功，其他状态码、连接失败、超时都算失败。每次结果都写进 journal（journalctl -u vogo-healthcheck）。
#   - 连续失败次数达到 FAILURE_THRESHOLD 时告警一次；仍未恢复时，每再失败 ALERT_REPEAT 次重复告警（0 表示不重复）。
#   - 告警命令执行失败（退出码非 0 或超时）时不算已告警，下一次探测再试。
#   - 告警过之后第一次成功时记录恢复，并执行 RECOVERY_COMMAND（可选）。
#   - 探测失败时脚本退出码为 1，systemctl status vogo-healthcheck 能看到最近一次失败。
#
# 参数（环境变量，写在 /etc/vogo/healthcheck.env，模板 healthcheck.env.example）：
#   HEALTHCHECK_URL       默认 http://127.0.0.1:8888/api/v1/health
#   HEALTHCHECK_TIMEOUT   单次请求超时秒数，默认 5
#   FAILURE_THRESHOLD     连续失败几次告警，默认 3（每分钟一次，约 3 分钟）
#   ALERT_REPEAT          未恢复时每再失败几次重复告警，默认 60（约 1 小时），0 不重复
#   ALERT_COMMAND         告警命令，用 bash -c 执行，最长 ALERT_TIMEOUT 秒；为空时只写 journal
#   RECOVERY_COMMAND      恢复命令（可选），同上
#   ALERT_TIMEOUT         告警、恢复命令的超时秒数，默认 30
# 告警、恢复命令可以使用这些环境变量：
#   VOGO_HEALTH_EVENT（alert 或 recovery）、VOGO_HEALTH_HOST（主机名）、VOGO_HEALTH_URL、
#   VOGO_HEALTH_STATUS（HTTP 状态码，连接失败为 000）、VOGO_HEALTH_FAILURES（连续失败次数）、
#   VOGO_HEALTH_DETAIL（响应正文或 curl 错误，最多 300 字符；双引号和反斜杠已换成单引号、去掉了换行等控制字符，
#   可以直接放进 JSON 字符串）
# 连续失败次数记在 $STATE_DIRECTORY（systemd 的 StateDirectory=，手工运行时默认 /var/lib/vogo-healthcheck）。

set -euo pipefail

HEALTHCHECK_URL="${HEALTHCHECK_URL:-http://127.0.0.1:8888/api/v1/health}"
HEALTHCHECK_TIMEOUT="${HEALTHCHECK_TIMEOUT:-5}"
FAILURE_THRESHOLD="${FAILURE_THRESHOLD:-3}"
ALERT_REPEAT="${ALERT_REPEAT:-60}"
ALERT_TIMEOUT="${ALERT_TIMEOUT:-30}"
ALERT_COMMAND="${ALERT_COMMAND:-}"
RECOVERY_COMMAND="${RECOVERY_COMMAND:-}"
STATE_DIR="${STATE_DIRECTORY:-/var/lib/vogo-healthcheck}"
FAILURES_FILE="$STATE_DIR/failures"
ALERTED_FILE="$STATE_DIR/alerted-at"
DETAIL_LIMIT=300

# stdout 接到 journal 时（systemd 设置 JOURNAL_STREAM）带上 syslog 级别前缀，journalctl -p 可以按级别过滤。
log() {
  local level="$1" priority
  shift
  case "$level" in
    error) priority=3 ;;
    warning) priority=4 ;;
    *) priority=6 ;;
  esac
  if [[ -n "${JOURNAL_STREAM:-}" ]]; then
    printf '<%s>%s\n' "$priority" "$*"
  else
    printf '%s %s\n' "$level" "$*"
  fi
}

require_whole_number() {
  local name="$1" value="$2" minimum="$3"
  if [[ ! "$value" =~ ^[0-9]+$ ]] || ((10#$value < minimum)); then
    log error "参数 $name=$value 无效：必须是不小于 $minimum 的整数"
    exit 2
  fi
}

read_counter() {
  local file="$1" value=""
  [[ -f "$file" ]] && value="$(<"$file")"
  [[ "$value" =~ ^[0-9]+$ ]] && printf '%d' "$((10#$value))" || printf '0'
}

write_counter() {
  printf '%d\n' "$2" >"$1.tmp" && mv -f "$1.tmp" "$1"
}

# run_hook 执行告警或恢复命令；命令本身的输出也进 journal。返回命令的退出码。
run_hook() {
  local event="$1" command="$2" failures="$3"
  VOGO_HEALTH_EVENT="$event" VOGO_HEALTH_HOST="$(hostname)" VOGO_HEALTH_URL="$HEALTHCHECK_URL" \
    VOGO_HEALTH_STATUS="$STATUS" VOGO_HEALTH_DETAIL="$DETAIL" VOGO_HEALTH_FAILURES="$failures" \
    timeout "$ALERT_TIMEOUT" bash -c "$command"
}

probe() {
  local output
  output="$(curl --silent --show-error --max-time "$HEALTHCHECK_TIMEOUT" --write-out '\n%{http_code}' \
    "$HEALTHCHECK_URL" 2>&1)" || true
  STATUS="${output##*$'\n'}"
  [[ "$STATUS" =~ ^[0-9]{3}$ ]] || STATUS=000
  # 换行变空格、去掉其他控制字符、双引号和反斜杠换成单引号：可以直接放进告警命令里的 JSON 字符串。
  DETAIL="$(printf '%s' "${output%$'\n'*}" | tr '\r\n\t' '   ' | tr -d '\000-\037\177' | tr '"\\' "''")"
  DETAIL="${DETAIL%"${DETAIL##*[![:space:]]}"}"
  DETAIL="${DETAIL:0:DETAIL_LIMIT}"
}

on_success() {
  local failures alerted_at
  failures="$(read_counter "$FAILURES_FILE")"
  alerted_at="$(read_counter "$ALERTED_FILE")"
  if ((alerted_at > 0)); then
    log info "就绪检查已恢复：连续失败 $failures 次后返回 200 url=$HEALTHCHECK_URL"
    if [[ -n "$RECOVERY_COMMAND" ]] && ! run_hook recovery "$RECOVERY_COMMAND" "$failures"; then
      log error "恢复通知命令执行失败（RECOVERY_COMMAND）"
    fi
  elif ((failures > 0)); then
    log info "就绪检查已恢复：连续失败 $failures 次（未达到告警阈值 $FAILURE_THRESHOLD）"
  else
    log info "就绪检查正常 status=200"
  fi
  write_counter "$FAILURES_FILE" 0
  write_counter "$ALERTED_FILE" 0
}

on_failure() {
  local failures alerted_at
  failures="$(($(read_counter "$FAILURES_FILE") + 1))"
  alerted_at="$(read_counter "$ALERTED_FILE")"
  write_counter "$FAILURES_FILE" "$failures"
  log warning "就绪检查失败 status=$STATUS failures=$failures/$FAILURE_THRESHOLD url=$HEALTHCHECK_URL detail=$DETAIL"
  ((failures >= FAILURE_THRESHOLD)) || return 0
  if ((alerted_at > 0)) && { ((ALERT_REPEAT == 0)) || ((failures - alerted_at < ALERT_REPEAT)); }; then
    return 0
  fi
  if [[ -z "$ALERT_COMMAND" ]]; then
    log error "就绪检查连续失败 $failures 次，未配置 ALERT_COMMAND，只记录在 journal"
  elif run_hook alert "$ALERT_COMMAND" "$failures"; then
    log error "就绪检查连续失败 $failures 次，已执行告警命令"
  else
    log error "就绪检查连续失败 $failures 次，告警命令执行失败（ALERT_COMMAND），下次探测重试"
    return 0
  fi
  write_counter "$ALERTED_FILE" "$failures"
}

main() {
  require_whole_number HEALTHCHECK_TIMEOUT "$HEALTHCHECK_TIMEOUT" 1
  require_whole_number FAILURE_THRESHOLD "$FAILURE_THRESHOLD" 1
  require_whole_number ALERT_REPEAT "$ALERT_REPEAT" 0
  require_whole_number ALERT_TIMEOUT "$ALERT_TIMEOUT" 1
  mkdir -p "$STATE_DIR"
  probe
  if [[ "$STATUS" == 200 ]]; then
    on_success
    return 0
  fi
  on_failure
  return 1
}

main "$@"
