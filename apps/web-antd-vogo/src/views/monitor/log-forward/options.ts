import type { LogForwardApi } from '#/api/monitor/log-forward';

import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';

/** 平台租户的编号：平台目标可外发服务运行日志并选择租户范围。 */
export const PLATFORM_TENANT_ID = 'default';

export const LOG_FORWARD_KINDS: readonly LogForwardApi.Kind[] = [
  'kafka',
  'elasticsearch',
  'splunk',
  'http',
];

export const LOG_FORWARD_LOG_TYPES: readonly LogForwardApi.LogType[] = [
  'operation',
  'admin_login',
  'member_login',
  'cron',
  'sms',
  'job',
  'runtime',
];

/** 平台目标可选的租户范围；租户目标固定为 own。 */
export const PLATFORM_TENANT_SCOPES: readonly LogForwardApi.TenantScope[] = [
  'platform',
  'all',
  'include',
  'exclude',
];

export const SASL_MECHANISMS: readonly LogForwardApi.SaslMechanism[] = [
  '',
  'PLAIN',
  'SCRAM-SHA-256',
  'SCRAM-SHA-512',
];

export const ES_AUTH_MODES: readonly LogForwardApi.AuthMode[] = ['none', 'apikey', 'basic'];

/** Elasticsearch 默认索引名，按日志时间（UTC）展开日期。 */
export const DEFAULT_ES_INDEX = 'vogo-logs-{yyyy.MM.dd}';

export function kindLabel(kind: string): string {
  return $t(`operations.logForward.kinds.${kind}`);
}

export function logTypeLabel(logType: string): string {
  return $t(`operations.logForward.logTypes.${logType}`);
}

export function scopeLabel(scope: string): string {
  return $t(`operations.logForward.scopes.${scope}`);
}

export function noticeKindLabel(kind: string): string {
  return $t(`operations.logForward.noticeKinds.${kind}`);
}

/** 接口返回 UTC 时间，按账号时区显示；空值显示破折号。 */
export function formatForwardTime(value: string): string {
  return value ? formatDateTime(value) : '—';
}
