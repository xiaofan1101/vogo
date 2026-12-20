import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import QueuePage from '../index.vue';

const api = vi.hoisted(() => ({
  access: vi.fn((_codes: string[]) => true),
  cancel: vi.fn(),
  list: vi.fn(),
  overview: vi.fn(),
  retry: vi.fn(),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: api.access }) }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${Object.values(params).join(',')}` : key,
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['openDeleted', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          slots.summary?.(),
          slots.search?.(),
          slots.batch?.(),
          slots.extra?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('#/api/system/operations', () => ({
  cancelQueueItemApi: api.cancel,
  getQueueListApi: api.list,
  getQueueOverviewApi: api.overview,
  retryQueueItemsApi: api.retry,
}));

const cleanup: (() => void)[] = [];

function overviewItem(queue: string, oldestPendingSeconds = 0) {
  return {
    failed: 0,
    latestError: '',
    oldestPendingSeconds,
    pending: 0,
    processing: 0,
    queue,
    total: 0,
  };
}

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(QueuePage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

async function openStatusFilter() {
  document
    .querySelector<HTMLElement>('[data-test="queue-status-filter"] .ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  return [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')];
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
  api.access.mockReturnValue(true);
});

describe('system queue page', () => {
  it('opens the first queue the user can see', async () => {
    api.overview.mockResolvedValue({ items: [overviewItem('attachment_delete')] });
    api.list.mockResolvedValue({ items: [], total: 0 });
    await mountPage();
    expect(api.list).toHaveBeenCalledTimes(1);
    expect(api.list).toHaveBeenCalledWith(expect.objectContaining({ queue: 'attachment_delete' }));
  });

  it('names queues in the current language and shows how long the oldest item has waited', async () => {
    api.overview.mockResolvedValue({
      items: [overviewItem('attachment_delete', 7200), overviewItem('export_task')],
    });
    api.list.mockResolvedValue({ items: [], total: 0 });
    await mountPage();
    const text = document.body.textContent ?? '';
    expect(text).toContain('operations.queue.names.attachment_delete');
    expect(text).toContain('operations.queue.backlogHours:2');
    expect(text.match(/operations\.queue\.oldestBacklog/g)).toHaveLength(1);
  });

  it('offers only the statuses of the selected queue and clears the filter when switching queues', async () => {
    api.overview.mockResolvedValue({
      items: [overviewItem('attachment_delete'), overviewItem('monitor_alert_delivery')],
    });
    api.list.mockResolvedValue({ items: [], total: 0 });
    await mountPage();
    const options = await openStatusFilter();
    const labels = options.map((option) => option.textContent?.trim());
    expect(labels).toContain('operations.queue.statuses.provisioning');
    expect(labels).not.toContain('operations.queue.statuses.sent');
    options.find((option) => option.textContent?.includes('statuses.failed'))!.click();
    await flush();
    [...document.querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.includes('common.search'))!
      .click();
    await flush();
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({ queue: 'attachment_delete', status: 'failed' }),
    );

    document.querySelectorAll<HTMLElement>('.ant-card.cursor-pointer')[1]!.click();
    await flush();
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({ queue: 'monitor_alert_delivery', status: undefined }),
    );
  });

  it('asks for confirmation before retrying or cancelling an item', async () => {
    api.overview.mockResolvedValue({ items: [overviewItem('attachment_delete')] });
    api.list.mockResolvedValue({
      items: [
        {
          canCancel: false,
          canRetry: true,
          error: 'boom',
          id: '9',
          queue: 'attachment_delete',
          retryCount: 1,
          status: 'failed',
          subject: '附件 1',
        },
      ],
      total: 1,
    });
    api.retry.mockResolvedValue({});
    const confirm = vi.spyOn(Modal, 'confirm').mockImplementation(() => ({
      destroy: vi.fn(),
      update: vi.fn(),
    }));
    await mountPage();
    const retry = () =>
      [...document.querySelectorAll<HTMLButtonElement>('.ant-table-tbody button')]
        .find((button) => button.textContent?.includes('operations.common.retry'))!
        .click();
    retry();
    await flush();
    expect(confirm).toHaveBeenCalledTimes(1);
    expect(api.retry).not.toHaveBeenCalled();

    confirm.mockImplementation((config) => {
      config.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    retry();
    await flush();
    expect(api.retry).toHaveBeenCalledWith('attachment_delete', ['9']);
  });

  it('searches by keyword and retries the selected failed items together', async () => {
    api.overview.mockResolvedValue({ items: [overviewItem('attachment_delete')] });
    const failed = (id: string) => ({
      canCancel: false,
      canRetry: true,
      error: 'boom',
      id,
      queue: 'attachment_delete',
      retryCount: 1,
      status: 'failed',
      subject: `附件 ${id}`,
    });
    api.list.mockResolvedValue({ items: [failed('9'), failed('10')], total: 2 });
    api.retry.mockResolvedValue({});
    await mountPage();

    const keyword = document.querySelector<HTMLInputElement>('[data-test="queue-keyword"]')!;
    keyword.value = 'disk';
    keyword.dispatchEvent(new Event('input', { bubbles: true }));
    [...document.querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.includes('common.search'))!
      .click();
    await flush();
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ keyword: 'disk' }));

    document.querySelector<HTMLInputElement>('.ant-table-thead .ant-checkbox-input')!.click();
    await flush();
    [...document.querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.includes('operations.queue.batchRetry'))!
      .click();
    await flush();
    expect(api.retry).not.toHaveBeenCalled();
    await vi.waitFor(() =>
      expect(document.querySelector('.ant-popover .ant-btn-primary')).toBeTruthy(),
    );
    document.querySelector<HTMLButtonElement>('.ant-popover .ant-btn-primary')!.click();
    await vi.waitFor(() =>
      expect(api.retry).toHaveBeenCalledWith('attachment_delete', ['9', '10']),
    );
  });
});

function batchButton(key: string) {
  return [...document.querySelectorAll('button')].find((item) => item.textContent?.trim() === key);
}
function exportRow(id: string, status: string) {
  return {
    id,
    status,
    queue: 'export_task',
    subject: `导出${id}`,
    canRetry: status === 'failed',
    canCancel: status !== 'failed',
    retryCount: 0,
    error: '',
  };
}
function checkbox(index: number) {
  return document.querySelectorAll<HTMLInputElement>('.ant-table-tbody .ant-checkbox-input')[
    index
  ]!;
}
it('only cancels pending rows across pages and clears selection after confirmation', async () => {
  api.access.mockImplementation((codes) => !codes.includes('system:queue:retry'));
  api.overview.mockResolvedValue({ items: [overviewItem('export_task')] });
  api.list.mockImplementation(async ({ page }) => ({
    items: [exportRow(String(page), 'queued'), exportRow('3', 'running'), exportRow('4', 'failed')],
    total: 23,
  }));
  await mountPage();
  const cancel = () => batchButton('operations.common.batchCancelPending')!;
  expect(batchButton('operations.queue.batchRetry')).toBeUndefined();
  expect(cancel().disabled).toBe(true);
  expect(checkbox(1).disabled).toBe(true);
  expect(checkbox(2).disabled).toBe(true);
  checkbox(0).click();
  await flush();
  document.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
  await flush();
  checkbox(0).click();
  await flush();
  expect(cancel().disabled).toBe(false);
  cancel().click();
  await flush();
  expect(api.cancel).not.toHaveBeenCalled();
  await vi.waitFor(() =>
    expect(document.querySelector('.ant-popover .ant-btn-primary')).toBeTruthy(),
  );
  document.querySelector<HTMLButtonElement>('.ant-popover .ant-btn-primary')!.click();
  await vi.waitFor(() => expect(api.cancel).toHaveBeenCalledWith('export_task', ['1', '2'], true));
  await flush();
  expect(cancel().disabled).toBe(true);
});
it('blocks mixed selections and clears the selection on a queue switch', async () => {
  api.overview.mockResolvedValue({
    items: [overviewItem('export_task'), overviewItem('attachment_delete')],
  });
  api.list.mockResolvedValue({
    items: [exportRow('1', 'queued'), exportRow('2', 'failed')],
    total: 2,
  });
  await mountPage();
  const retry = () => batchButton('operations.queue.batchRetry')!;
  const cancel = () => batchButton('operations.common.batchCancelPending')!;
  checkbox(0).click();
  await flush();
  expect(cancel().disabled).toBe(false);
  checkbox(1).click();
  await flush();
  expect(cancel().disabled).toBe(true);
  expect(retry().disabled).toBe(true);
  checkbox(0).click();
  await flush();
  expect(retry().disabled).toBe(false);
  document.querySelectorAll<HTMLElement>('.ant-card.cursor-pointer')[1]!.click();
  await flush();
  expect(checkbox(1).checked).toBe(false);
  expect(retry().disabled).toBe(true);
  expect(api.cancel).not.toHaveBeenCalled();
  expect(api.retry).not.toHaveBeenCalled();
});
