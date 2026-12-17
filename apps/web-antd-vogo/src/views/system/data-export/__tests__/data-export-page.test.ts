import type { DirectiveBinding, Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import { formatDateTime } from '@vben/utils';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import DataExportPage from '../index.vue';

const api = vi.hoisted(() => ({
  codes: [] as string[],
  create: vi.fn(),
  download: vi.fn(),
  list: vi.fn(),
  saveBlob: vi.fn(),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.includes(code)),
  }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('@vben/utils', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@vben/utils')>()),
  downloadFileFromBlob: api.saveBlob,
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/system/data-export', () => ({
  createDataExportApi: api.create,
  downloadDataExportApi: api.download,
  getDataExportListApi: api.list,
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

// 与 v-access:code 的真实行为一致：没有权限码时移除元素。
function removeWithoutCode(element: HTMLElement, binding: DirectiveBinding<string>) {
  if (binding.arg === 'code' && !api.codes.includes(binding.value)) element.remove();
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(DataExportPage) });
  app.use(Antd);
  app.directive('access', { mounted: removeWithoutCode });
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function record(overrides: Record<string, unknown>) {
  return {
    createdAt: '2026-12-01T08:00:00Z',
    createdBy: '1',
    createdByName: '管理员',
    downloadable: false,
    error: '',
    expiresAt: '2026-12-08T08:00:00Z',
    finishedAt: '',
    id: '10',
    size: 0,
    status: 'queued',
    ...overrides,
  };
}

function listResult(items: Record<string, unknown>[]) {
  return { items, retentionDays: 7, total: items.length };
}

function downloadButtons() {
  return [...document.querySelectorAll<HTMLButtonElement>('[data-test="data-export-download"]')];
}

function createButton() {
  return document.querySelector<HTMLButtonElement>('[data-test="data-export-create"]');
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

describe('tenant data export page', () => {
  it('lists exports with readable statuses and explains the export', async () => {
    api.codes = ['system:data-export:list'];
    api.list.mockResolvedValue(
      listResult([
        record({ downloadable: true, id: '11', size: 2048, status: 'success' }),
        record({ error: '数据导出失败，请稍后重新导出', id: '12', status: 'failed' }),
      ]),
    );
    await mountPage();

    expect(api.list).toHaveBeenCalledWith({ page: 1, pageSize: 10 });
    const text = document.body.textContent ?? '';
    expect(text).toContain('system.dataExport.statuses.success');
    expect(text).toContain('system.dataExport.statuses.failed');
    expect(text).toContain('2.00 KB');
    expect(text).toContain('管理员');
    // 与其他页面一样按界面时区显示为 YYYY-MM-DD HH:mm:ss。
    expect(text).toContain(formatDateTime('2026-12-01T08:00:00Z'));
    expect(text).toContain(formatDateTime('2026-12-08T08:00:00Z'));
    const notice = document.querySelector('[data-test="data-export-notice"]')?.textContent ?? '';
    expect(notice).toContain('system.dataExport.includes');
    expect(notice).toContain('system.dataExport.stripped');
    expect(notice).toContain('system.dataExport.notBackup');
    expect(notice).toContain('system.dataExport.retention:{"days":7}');
  });

  it('starts an export only after the confirmation is accepted', async () => {
    api.codes = ['system:data-export:list', 'system:data-export:create'];
    api.list.mockResolvedValue(listResult([]));
    api.create.mockResolvedValue({ id: '20', status: 'queued' });
    await mountPage();

    createButton()!.click();
    await flush();
    expect(api.create).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain('system.dataExport.confirmContent');

    api.list.mockResolvedValue(listResult([record({ id: '20', status: 'queued' })]));
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();
    expect(api.create).toHaveBeenCalledTimes(1);
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(createButton()!.disabled).toBe(true);
  });

  it('hides the create button from roles without the create code', async () => {
    api.codes = ['system:data-export:list'];
    api.list.mockResolvedValue(listResult([]));
    await mountPage();
    expect(createButton()).toBeNull();
  });

  it('offers download only on finished exports and only with the download code', async () => {
    const items = [
      record({ downloadable: true, id: '31', size: 10, status: 'success' }),
      record({ id: '32', status: 'running' }),
      record({ id: '33', status: 'expired' }),
      record({ id: '34', status: 'failed' }),
    ];
    api.codes = ['system:data-export:list'];
    api.list.mockResolvedValue(listResult(items));
    await mountPage();
    expect(downloadButtons()).toHaveLength(0);
    cleanup.splice(0).forEach((dispose) => dispose());

    api.codes = ['system:data-export:list', 'system:data-export:download'];
    const blob = new Blob(['zip']);
    api.download.mockResolvedValue(blob);
    await mountPage();
    const buttons = downloadButtons();
    expect(buttons).toHaveLength(1);
    buttons[0]!.click();
    await flush();
    expect(api.download).toHaveBeenCalledWith('31');
    expect(api.saveBlob).toHaveBeenCalledWith({ fileName: 'data-export-31.zip', source: blob });
  });

  it('refreshes while an export is queued or running and stops once it finishes', async () => {
    api.codes = ['system:data-export:list'];
    api.list.mockResolvedValue(listResult([record({ status: 'running' })]));
    await mountPage();
    expect(api.list).toHaveBeenCalledTimes(1);
    vi.advanceTimersByTime(3000);
    await flush();
    expect(api.list).toHaveBeenCalledTimes(2);

    api.list.mockResolvedValue(
      listResult([record({ downloadable: true, size: 10, status: 'success' })]),
    );
    vi.advanceTimersByTime(3000);
    await flush();
    vi.advanceTimersByTime(9000);
    await flush();
    expect(api.list).toHaveBeenCalledTimes(3);
  });

  it('stops refreshing once the page is left', async () => {
    api.codes = ['system:data-export:list'];
    api.list.mockResolvedValue(listResult([record({ status: 'queued' })]));
    await mountPage();
    cleanup.splice(0).forEach((dispose) => dispose());
    vi.advanceTimersByTime(9000);
    await flush();
    expect(api.list).toHaveBeenCalledTimes(1);
  });
});
