import type {
  AlertChannel,
  AlertDeliveryStatus,
  ExecutionStatus,
  HandlerType,
  JobCenterApi,
  JobStatus,
} from '#/api/job-center';

import { $t } from '#/locales';

type TaskCenterStatus = AlertDeliveryStatus | ExecutionStatus | JobStatus;

/** 与服务端任务中心的限制保持一致，最终以服务端校验为准。 */
export const MAX_JOB_SHARD_COUNT = 1000;
export const MIN_SCHEDULE_INTERVAL_SECONDS = 10;
export const MAX_ALERT_RECEIVERS = 20;
export const MIN_ALERT_COOLDOWN_SECONDS = 60;
/** 全局告警规则（匹配所有任务）在接口中的 jobId。 */
export const GLOBAL_ALERT_JOB_ID = '0';

/** 任务定义的文本与集合上限（字符数按 Unicode 字符计，标签键值按 UTF-8 字节计）。 */
export const MAX_JOB_CODE_LENGTH = 64;
export const MAX_JOB_NAME_LENGTH = 128;
export const MAX_JOB_DESCRIPTION_LENGTH = 2000;
export const MAX_JOB_CRON_LENGTH = 128;
export const MAX_JOB_TIMEZONE_LENGTH = 64;
export const MAX_JOB_AGENT_SELECTOR_PAIRS = 20;
export const MAX_AGENT_LABEL_KEY_BYTES = 128;
export const MAX_AGENT_LABEL_VALUE_BYTES = 512;
export const MAX_JOB_DEPENDENCIES = 20;
/** 一个任务最多的加密参数个数，与服务端一致。 */
export const MAX_JOB_SECRET_PARAMS = 64;

/** 内置脚本的任务类型（python、go）：只能启动编进 Agent 程序的脚本，管理这类任务要有脚本任务权限。 */
export const SCRIPT_HANDLER_TYPES: HandlerType[] = ['python', 'go'];

export function isScriptHandler(handlerType: HandlerType) {
  return SCRIPT_HANDLER_TYPES.includes(handlerType);
}

/** 执行配置表单得出的要保存的内容：不加密的配置和勾选了加密的参数。 */
export interface HandlerConfigResult {
  handlerParams: Record<string, unknown>;
  secretParams: JobCenterApi.SecretParam[];
}

const statusColors: Record<TaskCenterStatus, string> = {
  cancelled: 'default',
  cancelling: 'orange',
  disabled: 'default',
  dispatching: 'cyan',
  enabled: 'green',
  failed: 'red',
  queued: 'blue',
  running: 'processing',
  sending: 'processing',
  sent: 'green',
  skipped: 'default',
  succeeded: 'green',
  timed_out: 'volcano',
};

export function formatDuration(milliseconds: number) {
  if (!Number.isFinite(milliseconds) || milliseconds < 0) return '-';
  if (milliseconds < 1000) return `${milliseconds} ms`;
  if (milliseconds < 60_000) return `${(milliseconds / 1000).toFixed(1)} s`;
  return `${(milliseconds / 60_000).toFixed(1)} min`;
}

export function statusColor(status: TaskCenterStatus) {
  return statusColors[status] || 'default';
}

export function statusText(status: TaskCenterStatus) {
  return $t(`task-center.status.${status}`);
}

/** 告警渠道的选项和名称：任务告警和系统监控告警的规则表单、规则列表、投递记录共用这一份。 */
export function alertChannelOptions(): { label: string; value: AlertChannel }[] {
  return [
    { label: $t('notification-center.inbox'), value: 'inbox' },
    { label: $t('notification-center.email'), value: 'email' },
    { label: 'Webhook', value: 'webhook' },
    { label: $t('bot.channel'), value: 'bot' },
  ];
}

export function alertChannelLabel(channel: AlertChannel) {
  return alertChannelOptions().find((option) => option.value === channel)?.label ?? channel;
}
