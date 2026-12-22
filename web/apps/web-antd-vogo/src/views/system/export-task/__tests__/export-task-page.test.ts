import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import ExportTaskPage from '../index.vue';

const api = vi.hoisted(() => ({ codes: [] as string[], detail: vi.fn(), list: vi.fn() }));
vi.mock(
  '../../../../../../../../server/internal/service/system/exporttask/generated-permissions.json',
  () => ({
    default: {
      gen_admin_dept: {
        permissions: ['gencheck:admin-dept:list', 'gencheck:admin-dept:export'],
        titleKey: 'gencheck.generated.admin_dept.title',
      },
    },
  }),
);
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.includes(code)),
  }),
}));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { userId: '1' } }) }));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/system/operations', () => ({
  cancelExportTaskApi: vi.fn(),
  createExportTaskApi: vi.fn(),
  downloadExportTaskApi: vi.fn(),
  getExportTaskDetailApi: api.detail,
  getExportTaskListApi: api.list,
  retryExportTaskApi: vi.fn(),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(ExportTaskPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function task(overrides: Record<string, unknown>) {
  return {
    createdAt: '',
    createdBy: '1',
    createdByName: '我',
    error: '',
    expiresAt: '',
    exportType: 'user',
    fileName: '',
    fileSize: 0,
    finishedAt: '',
    id: '10',
    progress: 0,
    query: {},
    rowCount: 0,
    startedAt: '',
    status: 'succeeded',
    updatedAt: '',
    ...overrides,
  };
}

function descriptionValue(label: string) {
  const cell = [...document.querySelectorAll('.ant-drawer .ant-descriptions-item-label')].find(
    (item) => item.textContent?.trim() === label,
  );
  return cell?.nextElementSibling?.textContent?.trim() ?? '';
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.useRealTimers();
  vi.clearAllMocks();
  api.codes = [];
});

describe('export task page', () => {
  it('shows readable type and status names', async () => {
    api.list.mockResolvedValue({ items: [task({ status: 'running' })], total: 1 });
    await mountPage();
    const text = document.body.textContent ?? '';
    expect(text).toContain('operations.export.types.user');
    expect(text).toContain('operations.export.statuses.running');
  });

  it('uses the title of the generated page for its export task', async () => {
    api.list.mockResolvedValue({
      items: [task({ exportType: 'gen_admin_dept', status: 'success' })],
      total: 1,
    });
    await mountPage();
    expect(document.body.textContent).toContain('gencheck.generated.admin_dept.title');
  });

  it('refreshes while tasks are still running', async () => {
    api.list.mockResolvedValue({ items: [task({ status: 'running' })], total: 1 });
    await mountPage();
    expect(api.list).toHaveBeenCalledTimes(1);
    vi.advanceTimersByTime(3000);
    await flush();
    expect(api.list).toHaveBeenCalledTimes(2);

    api.list.mockResolvedValue({ items: [task({ status: 'succeeded' })], total: 1 });
    vi.advanceTimersByTime(3000);
    await flush();
    vi.advanceTimersByTime(9000);
    await flush();
    expect(api.list).toHaveBeenCalledTimes(3);
  });

  it('stops refreshing once the page is left, even if a refresh was still loading', async () => {
    api.list.mockResolvedValue({ items: [task({ status: 'running' })], total: 1 });
    await mountPage();
    let finish: (value: unknown) => void = () => {};
    api.list.mockReturnValue(new Promise((resolve) => (finish = resolve)));
    vi.advanceTimersByTime(3000);
    await flush();
    expect(api.list).toHaveBeenCalledTimes(2);
    cleanup.splice(0).forEach((dispose) => dispose());
    finish({ items: [task({ status: 'running' })], total: 1 });
    await flush();
    vi.advanceTimersByTime(9000);
    await flush();
    expect(api.list).toHaveBeenCalledTimes(2);
  });

  it('stops refreshing after a refresh fails instead of repeating the error', async () => {
    api.list.mockResolvedValue({ items: [task({ status: 'running' })], total: 1 });
    await mountPage();
    api.list.mockRejectedValue(new Error('offline'));
    vi.advanceTimersByTime(3000);
    await flush();
    vi.advanceTimersByTime(9000);
    await flush();
    expect(api.list).toHaveBeenCalledTimes(2);
  });

  it('leaves creating exports to the list pages instead of a hand-written query', async () => {
    api.codes = ['system:export:create', 'system:export:list'];
    api.list.mockResolvedValue({ items: [], total: 0 });
    await mountPage();
    expect(document.body.textContent).not.toContain('operations.export.create');
    expect(document.querySelector('textarea')).toBeNull();
  });

  it('lets auditors switch to every user’s exports without acting on them', async () => {
    api.codes = ['system:export:audit', 'system:export:download'];
    api.list.mockResolvedValue({
      items: [task({ createdBy: '2', createdByName: '张三', id: '11' })],
      total: 1,
    });
    await mountPage();
    document.querySelector<HTMLInputElement>('[data-test="export-scope-all"] input')!.click();
    await flush();
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ all: true }));
    expect(document.body.textContent).toContain('张三');
    const actions = [...document.querySelectorAll('.ant-table-tbody button')].map((button) =>
      button.textContent?.trim(),
    );
    expect(actions).not.toContain('operations.common.download');
  });
  it('shows every time in the detail drawer in local time instead of the raw UTC value', async () => {
    const times = {
      createdAt: '2026-12-09T03:30:47Z',
      expiresAt: '2026-12-16T03:31:02Z',
      finishedAt: '2026-12-09T03:31:02Z',
      startedAt: '2026-12-09T03:30:50Z',
    };
    api.list.mockResolvedValue({ items: [task(times)], total: 1 });
    api.detail.mockResolvedValue({ item: task(times) });
    await mountPage();

    [...document.querySelectorAll<HTMLButtonElement>('.ant-table-tbody button')]
      .find((button) => button.textContent?.trim() === 'operations.common.detail')!
      .click();
    await flush();

    for (const [field, value] of Object.entries(times)) {
      expect(descriptionValue(`operations.export.fields.${field}`), field).toBe(
        dayjs(value).format('YYYY-MM-DD HH:mm:ss'),
      );
    }
  });

  // 轮询请求晚于切换视图返回时，不能用旧视图的数据覆盖当前表格。
  it('ignores a refresh that returns after the view changed', async () => {
    api.codes = ['system:export:audit'];
    api.list.mockResolvedValue({ items: [task({ status: 'running' })], total: 1 });
    await mountPage();
    let finishStale: (value: unknown) => void = () => {};
    api.list.mockReturnValueOnce(new Promise((resolve) => (finishStale = resolve)));
    vi.advanceTimersByTime(3000);
    await flush();
    api.list.mockResolvedValue({
      items: [task({ createdBy: '2', createdByName: '张三', id: '11', status: 'running' })],
      total: 1,
    });
    document.querySelector<HTMLInputElement>('[data-test="export-scope-all"] input')!.click();
    await flush();
    finishStale({ items: [task({ createdByName: '旧视图', status: 'running' })], total: 1 });
    await flush();
    expect(document.body.textContent).toContain('张三');
    expect(document.body.textContent).not.toContain('旧视图');
  });
});
