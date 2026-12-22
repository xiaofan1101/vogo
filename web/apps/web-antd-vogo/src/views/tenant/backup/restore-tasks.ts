import type { TablePaginationConfig } from 'ant-design-vue';

import type { TenantRestoreApi } from '#/api/platform/backup';

import { onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue';

/** 有排队或进行中的恢复任务时刷新进度的间隔 */
export const RESTORE_REFRESH_INTERVAL_MS = 3000;

/** 还没结束的恢复任务（排队中、失败后等待重试、恢复中）：弹窗按它决定要不要继续刷新、能不能再发起。 */
export function hasUnfinishedRestore(tasks: Pick<TenantRestoreApi.Item, 'status'>[]): boolean {
  return tasks.some((task) => task.status === 'queued' || task.status === 'running');
}

/** 租户和会员恢复记录按提交时间倒序。翻看旧页时仍以最新任务判断进度。 */
export function useRestoreTasks<T extends { status: string }>(
  backupId: () => string | undefined,
  list: (params: {
    backupId: string;
    page: number;
    pageSize: number;
  }) => Promise<{ items: T[]; total: number }>,
  onFinished?: () => void,
) {
  const tasks = shallowRef<T[]>([]);
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const running = ref(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let request = 0;

  function stop() {
    request++;
    clearTimeout(timer);
  }

  async function loadTasks({
    current = 1,
    pageSize = pagination.pageSize,
  }: TablePaginationConfig = {}) {
    const id = backupId();
    if (!id) return;
    stop();
    const token = request;
    try {
      const [result, latest] = await Promise.all([
        list({ backupId: id, page: current, pageSize }),
        current > 1 && running.value ? list({ backupId: id, page: 1, pageSize: 10 }) : undefined,
      ]);
      if (token !== request) return;
      tasks.value = result.items;
      Object.assign(pagination, { current, pageSize, total: result.total });
      const wasRunning = running.value;
      running.value =
        hasUnfinishedRestore(result.items) || Boolean(latest && hasUnfinishedRestore(latest.items));
      if (wasRunning && !running.value) onFinished?.();
    } finally {
      if (token === request && running.value) {
        timer = setTimeout(() => loadTasks(pagination), RESTORE_REFRESH_INTERVAL_MS);
      }
    }
  }

  watch(
    backupId,
    (id) => {
      stop();
      running.value = false;
      tasks.value = [];
      pagination.current = 1;
      pagination.total = 0;
      if (id) void loadTasks();
    },
    { immediate: true },
  );
  onBeforeUnmount(stop);
  return { loadTasks, pagination, running, tasks };
}

/** 失败后等待重试的任务：排队中，已经执行过、有失败原因。 */
export function isRetryingRestore(
  task: Pick<TenantRestoreApi.Item, 'attempts' | 'error' | 'status'>,
): boolean {
  return task.status === 'queued' && task.attempts > 0 && Boolean(task.error);
}
