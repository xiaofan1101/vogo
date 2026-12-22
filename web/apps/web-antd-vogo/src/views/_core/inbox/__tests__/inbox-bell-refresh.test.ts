import type { Slots } from 'vue';

import { createApp, h, KeepAlive, nextTick, ref } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { notifyInboxChanged } from '#/api/notification-center/notice';

import Inbox from '../index.vue';

// 只替换请求，通知用真实的 notifyInboxChanged：顶部铃铛操作之后调用的就是它。
const request = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('#/api/request', () => ({ apiBaseURL: '', requestClient: request }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/inbox', query: {} }),
  useRouter: () => ({ replace: vi.fn() }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup:
      (_: unknown, { slots }: { slots: Slots }) =>
      () =>
        h('main', [slots.extra?.(), slots.batch?.(), slots.default?.()]),
  },
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

const isShown = ref(true);

async function mountInbox() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () => h(KeepAlive, null, [isShown.value ? h(Inbox) : h('p', 'other page')]),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}

function serveInbox(titles: string[]) {
  request.get.mockResolvedValue({
    items: titles.map((title, index) => ({
      content: '',
      createdAt: '2026-12-01 10:00:00',
      id: String(index + 1),
      isRead: false,
      title,
    })),
    total: titles.length,
    unreadCount: titles.length,
  });
}

beforeEach(() => {
  isShown.value = true;
  serveInbox(['今晚维护', '发票已开']);
  request.post.mockResolvedValue({});
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  Modal.destroyAll();
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('inbox page after a change made from the header bell', () => {
  it('shows the emptied inbox at once', async () => {
    const host = await mountInbox();
    expect(host.textContent).toContain('今晚维护');

    serveInbox([]);
    notifyInboxChanged();
    await flush();

    expect(host.textContent).not.toContain('今晚维护');
  });

  it('drops the selection, so a batch action cannot include removed messages', async () => {
    const host = await mountInbox();
    host.querySelector<HTMLInputElement>('tbody input[type="checkbox"]')!.click();
    await flush();
    expect(host.querySelectorAll('tbody .ant-checkbox-checked')).toHaveLength(1);

    notifyInboxChanged();
    await flush();

    expect(host.querySelectorAll('tbody .ant-checkbox-checked')).toHaveLength(0);
  });

  it('reloads only once for a change made on the page itself', async () => {
    const host = await mountInbox();
    request.get.mockClear();

    [...host.querySelectorAll('button')]
      .find((button) => button.textContent?.includes('notification-center.markAll'))!
      .click();
    await flush();

    expect(request.get).toHaveBeenCalledTimes(1);
  });

  it('does not load while another page is shown', async () => {
    await mountInbox();
    isShown.value = false;
    await flush();
    request.get.mockClear();

    notifyInboxChanged();
    await flush();

    expect(request.get).not.toHaveBeenCalled();
  });
});
