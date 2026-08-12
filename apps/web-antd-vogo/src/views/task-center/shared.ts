import type {
  AgentStatus,
  AlertDeliveryStatus,
  ExecutionStatus,
  JobStatus,
} from '#/api/job-center';

import { $t } from '#/locales';

type TaskCenterStatus = AgentStatus | AlertDeliveryStatus | ExecutionStatus | JobStatus;

const statusColors: Record<TaskCenterStatus, string> = {
  cancelled: 'default',
  cancelling: 'orange',
  disabled: 'default',
  dispatching: 'cyan',
  draining: 'orange',
  enabled: 'green',
  failed: 'red',
  offline: 'default',
  online: 'green',
  pending: 'gold',
  queued: 'blue',
  revoked: 'red',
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
