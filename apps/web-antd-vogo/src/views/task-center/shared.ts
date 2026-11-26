import type { AlertDeliveryStatus, ExecutionStatus, JobStatus } from '#/api/job-center';

import { $t } from '#/locales';

type TaskCenterStatus = AlertDeliveryStatus | ExecutionStatus | JobStatus;

/** 与服务端任务中心的限制保持一致，最终以服务端校验为准。 */
export const MAX_JOB_SHARD_COUNT = 1000;
export const MIN_SCHEDULE_INTERVAL_SECONDS = 10;
export const MAX_ALERT_RECEIVERS = 20;
export const MIN_ALERT_COOLDOWN_SECONDS = 60;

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
