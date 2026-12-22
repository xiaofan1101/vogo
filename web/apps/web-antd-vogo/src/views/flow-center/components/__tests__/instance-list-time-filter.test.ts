import type { Slots } from 'vue';

import { createApp, h, KeepAlive, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import InstanceList from '../instance-list.vue';

const api = vi.hoisted(() => ({ codes: [] as string[], list: vi.fn(), options: vi.fn() }));

vi.mock('#/locales', () => ({
  $t: (key: string, params: Record<string, unknown> = {}) => {
    if (key === 'core.list.separator') return '、';
    return Object.keys(params).length > 0 ? `${key}:${JSON.stringify(params)}` : key;
  },
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.includes(code)),
  }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/flow-center', () => ({
  getFlowInstancesApi: api.list,
  getFlowOptionsApi: api.options,
  getSelectedFlowOptionsApi: vi.fn(async () => ({ items: [] })),
}));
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

/** 流程在详情里办理成功后发出的通知。 */
const flowChanged = () => window.dispatchEvent(new Event('vogo:flow-changed'));

const row = (id: string, extra: Record<string, unknown> = {}) => ({
  currentHandlers: [],
  currentHandlerTotal: 0,
  currentStep: '',
  dueAt: '',
  id,
  title: `流程${id}`,
  ...extra,
});

async function mountList(props: { tasks?: boolean } = {}, shown = ref(true)) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () => h(KeepAlive, null, [shown.value ? h(InstanceList, props) : h('p', 'other page')]),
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

async function openTab(host: HTMLElement, name: string) {
  [...host.querySelectorAll<HTMLElement>('.ant-tabs-tab-btn')]
    .find((tab) => tab.textContent === `flow-center.${name}`)!
    .click();
  await flush();
}

beforeEach(() => {
  api.codes = [];
  api.list.mockReset();
  api.list.mockResolvedValue({ items: [], total: 0 });
  api.options.mockReset();
  api.options.mockResolvedValue({ items: [] });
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
    await mountList();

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
            items: [row('2', { number: 'DONE-1' })],
            total: 1,
          }),
    );
    const host = await mountList({ tasks: true });

    [...host.querySelectorAll<HTMLElement>('.ant-tabs-tab-btn')]
      .find((node) => node.textContent === 'flow-center.done')!
      .click();
    await flush();
    answerTodo({ items: [row('1', { number: 'TODO-1' })], total: 1 });
    await flush();

    expect(host.querySelector('.ant-table-tbody')?.textContent).toContain('DONE-1');
    expect(host.querySelector('.ant-table-tbody')?.textContent).not.toContain('TODO-1');
  });
});

describe('flow instance list paging', () => {
  it('goes back to the last page after the last todo on it is handled', async () => {
    const todos = Array.from({ length: 21 }, (_, index) => row(String(index + 1)));
    api.list.mockImplementation(({ page, pageSize }: { page: number; pageSize: number }) =>
      Promise.resolve({
        items: todos.slice((page - 1) * pageSize, page * pageSize),
        total: todos.length,
      }),
    );
    const host = await mountList({ tasks: true });
    host.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    await flush();
    const rows = () => host.querySelectorAll('.ant-table-tbody .ant-table-row').length;
    expect(rows()).toBe(1);

    todos.pop();
    flowChanged();
    await flush();

    expect(rows()).toBe(20);
    expect(host.querySelector('.ant-pagination-item-active')?.textContent).toBe('1');
  });
});

describe('flow instance list columns', () => {
  const headers = (host: HTMLElement) =>
    [...host.querySelectorAll('.ant-table-thead th')].map((cell) => cell.textContent?.trim());

  it('shows where each flow is and who has to act', async () => {
    api.list.mockResolvedValue({
      items: [
        row('1', {
          currentHandlers: ['张三', '李四'],
          currentHandlerTotal: 2,
          currentStep: '会签',
        }),
        row('2', { currentHandlers: ['张三', '李四', '王五'], currentHandlerTotal: 5 }),
      ],
      total: 2,
    });
    const host = await mountList();
    const [first, second] = [...host.querySelectorAll('.ant-table-tbody .ant-table-row')].map(
      (node) => [...node.querySelectorAll('td')].map((cell) => cell.textContent?.trim()),
    );
    expect(headers(host)).toEqual(
      expect.arrayContaining(['flow-center.currentStep', 'flow-center.currentHandlers']),
    );
    expect(first).toEqual(expect.arrayContaining(['会签', '张三、李四']));
    expect(second).toContain('flow-center.peopleMore:{"names":"张三、李四、王五","total":5}');
  });

  it('shows the deadline only in the todo tab', async () => {
    const host = await mountList({ tasks: true });
    expect(headers(host)).toContain('flow-center.dueAt');
    await openTab(host, 'done');
    expect(headers(host)).not.toContain('flow-center.dueAt');
  });
});

describe('flow instance list after a flow is handled elsewhere', () => {
  it('reloads once, and not after it is closed', async () => {
    await mountList({ tasks: true });
    api.list.mockClear();
    flowChanged();
    await flush();
    expect(api.list).toHaveBeenCalledTimes(1);

    cleanup.splice(0).forEach((dispose) => dispose());
    flowChanged();
    await flush();
    expect(api.list).toHaveBeenCalledTimes(1);
  });

  it('waits until a cached list is shown again', async () => {
    const shown = ref(true);
    await mountList({ tasks: true }, shown);
    shown.value = false;
    await flush();
    api.list.mockClear();
    flowChanged();
    await flush();
    expect(api.list).not.toHaveBeenCalled();

    shown.value = true;
    await flush();
    expect(api.list).toHaveBeenCalledTimes(1);
  });
});

describe('flow instance list filters', () => {
  const kinds = () => api.options.mock.calls.map(([kind]) => kind);

  it.each([
    { codes: [], offered: ['definitions'] },
    { codes: ['flow:task:handle'], offered: ['definitions', 'users'] },
    { codes: ['flow:definition:list'], offered: ['definitions', 'users'] },
    { codes: ['flow:instance:manage'], offered: ['definitions', 'users'] },
  ])('offers the filters $codes may look up: $offered', async ({ codes, offered }) => {
    api.codes = codes;
    await mountList();
    await clickButton('flow-center.moreFilters');
    expect(kinds()).toEqual(offered);
  });

  it('filters by department only in the management view', async () => {
    api.codes = ['flow:instance:manage'];
    api.options.mockImplementation(async (kind: string) => ({
      items: [{ id: `${kind}-1`, name: kind }],
    }));
    const host = await mountList();
    await openTab(host, 'manage');
    await clickButton('flow-center.moreFilters');
    expect(kinds()).toEqual(['definitions', 'users', 'depts']);
    [...document.querySelectorAll('.ant-popover .ant-select')]
      .at(-1)!
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((item) => item.textContent?.trim() === 'depts')!
      .click();
    await flush();
    await clickButton('common.search');
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({ deptId: 'depts-1', view: 'manage' }),
    );

    await openTab(host, 'related');
    const [last] = api.list.mock.lastCall!;
    expect(last.view).toBe('related');
    expect(last.deptId).toBeUndefined();
  });
});
