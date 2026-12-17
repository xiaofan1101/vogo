import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { cronExecutionStatus } from '../cron-status';
import CronPage from '../index.vue';

const api = vi.hoisted(() => ({ handlers: vi.fn(), list: vi.fn(), logs: vi.fn() }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/api/system/cron', () => ({
  confirmCronLogApi: vi.fn(),
  deleteCronApi: vi.fn(),
  getCronHandlersApi: api.handlers,
  getCronListApi: api.list,
  getCronLogApi: api.logs,
  getCronLogDetailApi: vi.fn(),
  retryCronLogApi: vi.fn(),
  runCronApi: vi.fn(),
  setCronStatusApi: vi.fn(),
}));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
// 页面监听 change 事件；不声明时会落到根元素上，被表格勾选框冒泡的原生 change 触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          slots.search?.(),
          slots.batch?.(),
          slots.extra?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('../edit.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

const task = {
  concurrent: false,
  cronExpression: '0 0 2 * * *',
  groupName: 'default',
  invokeTarget: 'cleanExpiredLogs',
  misfirePolicy: 1,
  remark: '',
  sort: 0,
  status: 1,
};

async function mountPage() {
  api.list.mockResolvedValue({
    items: [
      {
        ...task,
        id: '1',
        lastRunAt: '2026-12-08 02:00:03',
        lastRunError: 'disk full',
        lastRunStatus: 2,
        name: '清理日志',
      },
      { ...task, id: '2', lastRunStatus: null, name: '新任务' },
    ],
    total: 2,
  });
  api.logs.mockResolvedValue({ items: [], total: 0 });
  api.handlers.mockResolvedValue({ items: ['cleanExpiredLogs', 'export_task_process'] });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(CronPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function rowOf(name: string) {
  return [...document.querySelectorAll<HTMLElement>('main .ant-table-tbody tr.ant-table-row')].find(
    (row) => row.textContent?.includes(name),
  )!;
}

function lastRunOf(name: string, title = 'listColumns.lastRunStatus') {
  const header = [...document.querySelectorAll('main .ant-table-thead th')].map((cell) =>
    cell.textContent?.trim(),
  );
  return rowOf(name).children[header.indexOf(title)] as HTMLElement;
}

function clickButton(root: ParentNode, label: string) {
  [...root.querySelectorAll<HTMLButtonElement>('button')]
    .find((button) => button.textContent?.trim() === label)!
    .click();
}

function logDrawer() {
  return document.querySelector<HTMLElement>('.ant-drawer-content')!;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('cron runs', () => {
  it('names every execution status and falls back to unknown', () => {
    expect(cronExecutionStatus(1)).toEqual({ color: 'green', labelKey: 'system.texts.succeeded' });
    expect(cronExecutionStatus(2).color).toBe('red');
    expect(cronExecutionStatus(99).labelKey).toBe('system.texts.cronUnknown');
  });

  it('shows the latest run of each task in the list', async () => {
    await mountPage();
    const failed = lastRunOf('清理日志');
    expect(failed.querySelector('.ant-tag')?.textContent?.trim()).toBe('system.texts.failed');
    expect(failed.querySelector('.ant-tag-red')).not.toBeNull();
    expect(failed.textContent).not.toContain('2026-12-08 02:00:03');
    expect(lastRunOf('清理日志', 'listColumns.lastRunAt').textContent).toContain(
      '2026-12-08 02:00:03',
    );
    expect(lastRunOf('新任务').textContent?.trim()).toBe('system.texts.neverRun');
  });

  it('opens the logs of every task, deleted ones included, filtered by name and target', async () => {
    await mountPage();
    clickButton(document, 'system.texts.allCronLogs');
    await flush();

    expect(logDrawer().querySelector('.ant-drawer-title')?.textContent).toBe(
      'system.texts.allCronLogs',
    );
    expect(api.logs).toHaveBeenLastCalledWith(
      expect.objectContaining({ invokeTarget: undefined, taskId: undefined, taskName: undefined }),
    );
    const name = logDrawer().querySelector<HTMLInputElement>(
      'input[placeholder="system.texts.taskName"]',
    )!;
    name.value = '已删除的任务';
    name.dispatchEvent(new Event('input', { bubbles: true }));
    const target = [...logDrawer().querySelectorAll<HTMLElement>('.ant-select')].find((select) =>
      select.textContent?.includes('system.texts.invocationTarget'),
    )!;
    target
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((option) => option.textContent?.includes('cleanExpiredLogs'))!
      .click();
    await flush();
    clickButton(logDrawer(), 'common.search');
    await flush();

    expect(api.logs).toHaveBeenLastCalledWith(
      expect.objectContaining({
        invokeTarget: 'cleanExpiredLogs',
        taskId: undefined,
        taskName: '已删除的任务',
      }),
    );
  });

  it('opens the logs of one task without the name and target filters', async () => {
    await mountPage();
    clickButton(rowOf('清理日志'), 'system.texts.logs');
    await flush();

    expect(logDrawer().querySelector('input[placeholder="system.texts.taskName"]')).toBeNull();
    expect(api.logs).toHaveBeenLastCalledWith(
      expect.objectContaining({ invokeTarget: undefined, taskId: '1', taskName: undefined }),
    );
  });
});
