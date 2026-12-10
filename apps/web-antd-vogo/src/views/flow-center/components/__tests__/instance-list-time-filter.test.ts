import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import InstanceList from '../instance-list.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/flow-center', () => ({ getFlowInstancesApi: api.list }));
vi.mock('../delegation.vue', () => ({ default: { render: () => null } }));
vi.mock('../instance-detail.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let i = 0; i < 4; i++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function clickButton(text: string) {
  const target = [...document.querySelectorAll<HTMLButtonElement>('button')]
    .toReversed()
    .find((node) => node.textContent?.replaceAll(' ', '') === text);
  expect(target, `button ${text}`).toBeDefined();
  target!.click();
  await flush();
}

beforeEach(() => {
  api.list.mockReset();
  api.list.mockResolvedValue({ items: [], total: 0 });
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.useRealTimers();
});

describe('flow instance list time filter', () => {
  it('searches the whole of today with time bounds that carry the time zone', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 8, 7, 10, 15, 30));
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({ render: () => h(InstanceList) });
    app.use(Antd);
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    await flush();

    await clickButton('flow-center.moreFilters');
    document
      .querySelector<HTMLInputElement>('.ant-picker-range .ant-picker-input input')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    await clickButton('core.datePicker.today');
    await clickButton('common.search');

    // 服务端用 gtime 解析：不带时区的时间按服务器时区解释，浏览器与服务器时区不同时会差几个小时。
    // 上限含所选的最后一秒（<=），按微秒精度补到这一秒末尾。
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({
        createdFrom: new Date(2026, 8, 7).toISOString(),
        createdTo: new Date(2026, 8, 7, 23, 59, 59).toISOString().replace('.000Z', '.999999Z'),
      }),
    );
  });
});
