import type { TenantRestoreApi } from '#/api/platform/backup';

/** 有排队或进行中的恢复任务时刷新进度的间隔 */
export const RESTORE_REFRESH_INTERVAL_MS = 3000;

/** 还没结束的恢复任务（排队中、失败后等待重试、恢复中）：弹窗按它决定要不要继续刷新、能不能再发起。 */
export function hasUnfinishedRestore(tasks: Pick<TenantRestoreApi.Item, 'status'>[]): boolean {
  return tasks.some((task) => task.status === 'queued' || task.status === 'running');
}

/** 失败后等待重试的任务：排队中，已经执行过、有失败原因。 */
export function isRetryingRestore(
  task: Pick<TenantRestoreApi.Item, 'attempts' | 'error' | 'status'>,
): boolean {
  return task.status === 'queued' && task.attempts > 0 && Boolean(task.error);
}
