import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import QueuePage from '../index.vue';

const api = vi.hoisted(() => ({
  cancel: vi.fn(),
  list: vi.fn(),
  overview: vi.fn(),
  retry: vi.fn(),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${Object.values(params).join(',')}` : key,
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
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
    vi.spyOn(Modal, 'confirm').mockImplementation((config) => {
      config.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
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
    expect(api.retry).toHaveBeenCalledWith('attachment_delete', ['9', '10']);
  });
});
