import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import Inbox from '../index.vue';

const api = vi.hoisted(() => ({ detail: vi.fn() }));

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/inbox', query: { id: '1' } }),
  useRouter: () => ({ replace: vi.fn() }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup:
      (_: unknown, { slots }: { slots: Slots }) =>
      () =>
        h('main', slots.default?.()),
  },
}));
vi.mock('#/api/notification-center/notice', () => ({
  clearInboxApi: vi.fn(),
  dismissInboxItemApi: vi.fn(),
  getInboxApi: vi.fn(async () => ({ items: [], total: 0, unreadCount: 0 })),
  getInboxDetailApi: api.detail,
  markAllInboxReadApi: vi.fn(),
  markInboxReadApi: vi.fn(),
  markInboxReadBatchApi: vi.fn(),
  notifyInboxChanged: vi.fn(),
}));
vi.mock('#/views/flow-center/components/instance-detail.vue', () => ({
  // 异步组件按这个标记取 default。
  __esModule: true,
  default: {
    props: ['id', 'open'],
    setup: (props: { id: string; open: boolean }) => () =>
      props.open ? h('div', { 'data-test': 'flow-detail' }, props.id) : null,
  },
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function openMessage(flowInstanceId: string) {
  api.detail.mockResolvedValue({
    item: {
      content: '正文',
      createdAt: '2026-12-01 10:00:00',
      flowInstanceId,
      id: '1',
      isRead: true,
      title: '新的流程待办',
    },
  });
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
  expect(document.querySelector('.ant-drawer')?.textContent).toContain('正文');
}

const viewFlow = () =>
  [...document.querySelectorAll<HTMLButtonElement>('.ant-drawer button')].find((node) =>
    node.textContent?.includes('notification-center.viewFlow'),
  );

beforeEach(() => vi.clearAllMocks());

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
});

describe('inbox messages about flows', () => {
  it('opens the flow the message is about', async () => {
    await openMessage('90071992547409933');
    viewFlow()!.click();
    await flush();
    expect(document.querySelector('[data-test="flow-detail"]')?.textContent).toBe(
      '90071992547409933',
    );
  });

  it('offers no flow for other messages', async () => {
    await openMessage('');
    expect(viewFlow()).toBeUndefined();
  });
});
