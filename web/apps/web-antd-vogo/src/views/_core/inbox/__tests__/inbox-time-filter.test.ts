import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import Inbox from '../index.vue';

const api = vi.hoisted(() => ({ inbox: vi.fn() }));

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }), useRouter: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/notification-center/notice', () => ({
  clearInboxApi: vi.fn(),
  dismissInboxItemApi: vi.fn(),
  getInboxApi: api.inbox,
  getInboxDetailApi: vi.fn(),
  markAllInboxReadApi: vi.fn(),
  markInboxReadApi: vi.fn(),
  markInboxReadBatchApi: vi.fn(),
  notifyInboxChanged: vi.fn(),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let i = 0; i < 4; i++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function clickButton(text: string) {
  const target = [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (node) => node.textContent?.replaceAll(' ', '') === text,
  );
  expect(target, `button ${text}`).toBeDefined();
  target!.click();
  await flush();
}

beforeEach(() => {
  api.inbox.mockReset();
  api.inbox.mockResolvedValue({ items: [], total: 0, unreadCount: 0 });
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.useRealTimers();
});

describe('inbox time filter', () => {
  it('searches the whole of today with the time bounds the server accepts', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 8, 7, 10, 15, 30));
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({ render: () => h(Inbox) });
    app.use(Antd);
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    await flush();

    document
      .querySelector<HTMLInputElement>('.ant-picker-range .ant-picker-input input')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    await clickButton('core.datePicker.today');
    await clickButton('common.search');

    // 服务端按 RFC 3339 解析，上限不含：今天从零点起，到明天零点为止。
    expect(api.inbox).toHaveBeenLastCalledWith(
      expect.objectContaining({
        createdFrom: new Date(2026, 8, 7).toISOString(),
        createdTo: new Date(2026, 8, 8).toISOString(),
      }),
    );
  });
});
