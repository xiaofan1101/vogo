import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import RestoreModal from '../restore-modal.vue';
import {
  hasUnfinishedRestore,
  isRetryingRestore,
  RESTORE_REFRESH_INTERVAL_MS,
} from '../restore-tasks';

const mocks = vi.hoisted(() => ({ list: vi.fn(), restore: vi.fn(), success: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/platform/backup', () => ({
  getTenantRestoreListApi: mocks.list,
  restoreTenantBackupApi: mocks.restore,
}));
vi.mock('@vben/utils', () => ({ formatDateTime: (value: string) => `time:${value}` }));
vi.mock('ant-design-vue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('ant-design-vue')>();
  return { ...actual, message: { success: mocks.success } };
});

const cleanup: (() => void)[] = [];

function task(status: string, extra: Record<string, unknown> = {}) {
  return {
    attempts: 1,
    backupId: 'b1',
    createdAt: '2026-12-15T08:00:00Z',
    createdBy: '1',
    createdByName: 'admin',
    error: '',
    finishedAt: '',
    id: `t-${status}`,
    nextAttemptAt: '',
    renamedAdmins: [],
    startedAt: '',
    status,
    tenantId: 'tenant_a',
    ...extra,
  };
}

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await Promise.resolve();
  }
}

async function mountModal() {
  const open = ref(false);
  const restored = vi.fn();
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () =>
      h(RestoreModal, {
        onRestored: restored,
        open: open.value,
        'onUpdate:open': (value: boolean) => (open.value = value),
        record: { id: 'b1', tenantId: 'tenant_a' } as any,
      }),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  open.value = true;
  await flush();
  return { restored };
}

beforeEach(() => {
  vi.useFakeTimers();
  mocks.restore.mockResolvedValue({ id: 't-queued', status: 'queued', tenantId: 'tenant_a' });
});
afterEach(() => {
  cleanup.splice(0).forEach((fn) => fn());
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe('恢复任务的状态判断', () => {
  it('排队中和恢复中算没结束，失败后等待重试的是排队中且有原因', () => {
    expect(hasUnfinishedRestore([task('success'), task('queued')])).toBe(true);
    expect(hasUnfinishedRestore([task('running')])).toBe(true);
    expect(hasUnfinishedRestore([task('success'), task('failed')])).toBe(false);
    expect(isRetryingRestore(task('queued', { error: '读备份出错' }))).toBe(true);
    expect(isRetryingRestore(task('queued', { attempts: 0 }))).toBe(false);
  });
});

describe('恢复租户备份的弹窗', () => {
  it('写明恢复期间只能查看；发起后显示后台任务进度，做完后通知列表刷新', async () => {
    mocks.list.mockResolvedValueOnce({ items: [], total: 0 });
    const { restored } = await mountModal();
    expect(document.querySelector('[data-test="restore-maintenance-hint"]')?.textContent).toContain(
      'tenant.backup.restoreMaintenanceHint',
    );

    mocks.list.mockResolvedValueOnce({ items: [task('running')], total: 1 });
    const ok = [...document.querySelectorAll<HTMLButtonElement>('.ant-modal-footer button')].at(-1);
    ok?.click();
    await flush();
    expect(mocks.restore).toHaveBeenCalledWith('b1');
    expect(mocks.success).toHaveBeenCalledWith('tenant.backup.restoreQueued');
    expect(document.body.textContent).toContain('tenant.backup.restoreRunning');
    expect(ok?.disabled).toBe(true);

    mocks.list.mockResolvedValueOnce({
      items: [task('success', { renamedAdmins: [{ from: 'ops', id: '9', to: 'ops_restored' }] })],
      total: 1,
    });
    await vi.advanceTimersByTimeAsync(RESTORE_REFRESH_INTERVAL_MS);
    await flush();
    expect(document.body.textContent).toContain('ops → ops_restored');
    expect(restored).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(RESTORE_REFRESH_INTERVAL_MS * 2);
    expect(mocks.list).toHaveBeenCalledTimes(3);
  });

  it('查看旧记录时仍跟踪首页正在执行的任务，完成后保留当前页', async () => {
    let active = true;
    mocks.list.mockImplementation(async ({ page }) => ({
      items: [task(page === 1 && active ? 'running' : 'success', { id: String(page) })],
      total: 15,
    }));
    const { restored } = await mountModal();
    const ok = [...document.querySelectorAll<HTMLButtonElement>('.ant-modal-footer button')].at(-1);
    document.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    await flush();
    expect(mocks.list).toHaveBeenCalledWith({ backupId: 'b1', page: 2, pageSize: 10 });
    expect(ok?.disabled).toBe(true);
    expect(restored).not.toHaveBeenCalled();
    active = false;
    await vi.advanceTimersByTimeAsync(RESTORE_REFRESH_INTERVAL_MS);
    await flush();
    expect(restored).toHaveBeenCalledTimes(1);
    expect(ok?.disabled).toBe(false);
    expect(document.querySelector('.ant-pagination-item-active')?.textContent).toBe('2');
  });
});
