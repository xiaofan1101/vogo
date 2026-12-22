import type { Slots } from 'vue';
import type { Router } from 'vue-router';

import { createApp, defineComponent, h, KeepAlive, nextTick } from 'vue';
import { createMemoryHistory, createRouter, RouterView } from 'vue-router';

import { getTabKey } from '@vben/stores';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import routes from '#/router/routes/modules/vben';

import Inbox from '../index.vue';

const api = vi.hoisted(() => ({ detail: vi.fn() }));

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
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

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function createInboxRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/inbox', name: 'Inbox', component: Inbox },
      { path: '/other', name: 'Other', component: defineComponent(() => () => h('p', 'other')) },
    ],
  });
}

// 与后台布局一样把打开过的页面缓存起来。
async function mountAt(address: string, router = createInboxRouter()) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () =>
      h(RouterView, null, {
        default: ({ Component }: { Component: any }) => h(KeepAlive, null, [Component]),
      }),
  });
  app.use(Antd);
  app.use(router);
  app.config.errorHandler = () => {};
  await router.push(address);
  app.mount(host);
  const dispose = () => {
    app.unmount();
    host.remove();
  };
  cleanup.push(dispose);
  await flush();
  return router;
}

// 顶部铃铛点一条消息时的跳转。
async function clickBellMessage(router: Router, id: string) {
  await router.push({ name: 'Inbox', query: { id } });
  await flush();
}

const isDetailOpen = () => document.querySelector('.ant-drawer-open') !== null;

async function closeDetail() {
  document.querySelector<HTMLButtonElement>('.ant-drawer-close')!.click();
  await flush();
}

beforeEach(() => {
  api.detail.mockImplementation(async (id: string) => ({
    item: {
      content: '正文',
      createdAt: '2026-12-01 10:00:00',
      id,
      isRead: true,
      title: `消息${id}`,
    },
  }));
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('opening an inbox message by address', () => {
  it('opens the same message again after its detail was closed', async () => {
    const router = await mountAt('/other');
    await clickBellMessage(router, '1');
    expect(isDetailOpen()).toBe(true);

    await closeDetail();
    expect(isDetailOpen()).toBe(false);

    await clickBellMessage(router, '1');
    expect(isDetailOpen()).toBe(true);
    expect(api.detail).toHaveBeenCalledTimes(2);
  });

  it('opens the same message again after it could not be loaded', async () => {
    const router = await mountAt('/inbox');
    api.detail.mockRejectedValueOnce(new Error('offline'));
    await clickBellMessage(router, '1');
    expect(isDetailOpen()).toBe(false);

    await clickBellMessage(router, '1');
    expect(isDetailOpen()).toBe(true);
  });

  it('opens the addressed message after a page refresh, and none once it was closed', async () => {
    const router = await mountAt('/inbox?id=1');
    expect(isDetailOpen()).toBe(true);

    await closeDetail();
    expect(router.currentRoute.value.fullPath).toBe('/inbox');
  });

  it('follows the browser back and forward buttons', async () => {
    const router = await mountAt('/inbox');
    await clickBellMessage(router, '1');

    router.back();
    await flush();
    expect(isDetailOpen()).toBe(false);

    router.forward();
    await flush();
    expect(isDetailOpen()).toBe(true);
  });

  it('does not go back to the closed message', async () => {
    const router = await mountAt('/other');
    await clickBellMessage(router, '1');
    await closeDetail();

    router.back();
    await flush();
    expect(router.currentRoute.value.fullPath).toBe('/other');
  });

  it('ignores the id in the address of another page while it is cached', async () => {
    const router = await mountAt('/inbox');
    await router.push('/other?id=9');
    await flush();
    expect(api.detail).not.toHaveBeenCalled();
  });

  it('keeps one tab whichever message is open', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes });
    await router.push('/inbox');
    const tabKey = getTabKey(router.currentRoute.value);
    await router.push('/inbox?id=1');
    expect(getTabKey(router.currentRoute.value)).toBe(tabKey);
  });
});
