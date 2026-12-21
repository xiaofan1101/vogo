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

describe('flow instance list tabs', () => {
  it('keeps the list of the current tab when the previous tab answers later', async () => {
    let answerTodo: (value: unknown) => void = () => {};
    api.list.mockImplementation((params: { view: string }) =>
      params.view === 'todo'
        ? new Promise((resolve) => (answerTodo = resolve))
        : Promise.resolve({
            items: [{ id: '2', number: 'DONE-1', title: '已办的流程' }],
            total: 1,
          }),
    );
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({ render: () => h(InstanceList, { tasks: true }) });
    app.use(Antd);
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    await flush();

    [...host.querySelectorAll<HTMLElement>('.ant-tabs-tab-btn')]
      .find((node) => node.textContent === 'flow-center.done')!
      .click();
    await flush();
    answerTodo({ items: [{ id: '1', number: 'TODO-1', title: '待办的流程' }], total: 1 });
    await flush();

    expect(host.querySelector('.ant-table-tbody')?.textContent).toContain('DONE-1');
    expect(host.querySelector('.ant-table-tbody')?.textContent).not.toContain('TODO-1');
  });
});
