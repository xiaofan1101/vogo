import type { Component, Slots } from 'vue';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import labels from '../../../locales/langs/zh-CN/flow-center.json';
import ActorSelect from '../components/actor-select.vue';
import Delegation from '../components/delegation.vue';
import FlowForm from '../components/flow-form.vue';
import Instances from '../instances.vue';
import Launch from '../start.vue';
const api = vi.hoisted(() => ({
  list: vi.fn(),
  definitions: vi.fn(),
  definition: vi.fn(),
  start: vi.fn(),
  detail: vi.fn(),
  delegation: vi.fn(),
  options: vi.fn(),
  saveDelegation: vi.fn(),
  manage: false,
}));
// 外框只负责标题和布局，这里换成只渲染标题、说明和各插槽的替身，不拉起回收站接口和路由。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    props: ['description', 'title'],
    setup(props: { description?: string; title?: string }, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          h('h1', props.title),
          props.description ? h('p', props.description) : null,
          slots.search?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => api.manage }) }));
vi.mock('@vben/stores', () => ({
  useUserStore: () => ({ userInfo: { userId: '90071992547409931' } }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string) => labels[key.replace('flow-center.', '') as keyof typeof labels] || key,
}));
vi.mock('#/api/flow-center', () => ({
  getFlowInstancesApi: api.list,
  getFlowDefinitionsApi: api.definitions,
  getFlowDefinitionApi: api.definition,
  startFlowApi: api.start,
  getFlowDetailApi: api.detail,
  getFlowOptionsApi: api.options,
  getSelectedFlowOptionsApi: vi.fn(async () => ({ items: [] })),
  getFlowDelegationApi: api.delegation,
  updateFlowDelegationApi: api.saveDelegation,
  actFlowApi: vi.fn(),
}));
const RFC3339_WITH_OFFSET = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}[+-]\d{2}:\d{2}$/;
const clean: (() => void)[] = [];
async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
async function mount(component: Component, props: Record<string, unknown> = {}) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(component, props) });
  app.use(Antd);
  app.mount(host);
  clean.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}
// 在输入框上按下鼠标打开日期弹层，返回弹层里的快捷项文字。
async function openPickerPresets(input: HTMLInputElement) {
  input.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  expect(document.querySelector('.ant-picker-dropdown .ant-picker-panel')).not.toBeNull();
  return [...document.querySelectorAll('.ant-picker-presets li')].map((item) =>
    item.textContent?.trim(),
  );
}
function button(host: ParentNode, label: string) {
  const b = [...host.querySelectorAll<HTMLButtonElement>('button')].find(
    (b) => b.textContent?.replaceAll(/\s/g, '') === label.replaceAll(/\s/g, ''),
  );
  expect(b, `button ${label}`).toBeDefined();
  return b!;
}
beforeEach(() => {
  vi.clearAllMocks();
  api.manage = false;
  api.list.mockResolvedValue({ items: [], total: 0 });
  api.options.mockResolvedValue({ items: [] });
});
afterEach(() => {
  clean.splice(0).forEach((fn) => fn());
  document.body.innerHTML = '';
});
async function choices(select: Element) {
  select
    .querySelector('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  return [...document.querySelectorAll('.ant-select-item-option')].map((item) =>
    item.textContent?.trim(),
  );
}
describe('flow center', () => {
  it.each(['definitions', 'depts'])('lists %s by name without their ids', async (kind) => {
    api.options.mockResolvedValue({ items: [{ id: '90071992547409932', name: '请假' }] });
    const host = await mount(ActorSelect, { kind });
    expect(await choices(host.querySelector('.ant-select')!)).toEqual(['请假']);
  });
  it('does not offer yourself as your own delegate', async () => {
    api.options.mockResolvedValue({
      items: [
        { id: '90071992547409931', name: '本人' },
        { id: '20', name: '张三' },
      ],
    });
    api.delegation.mockResolvedValue({
      delegateId: '',
      startsAt: '',
      endsAt: '',
      enabled: false,
      revision: 0,
    });
    const open = ref(false);
    await mount({ render: () => h(Delegation, { open: open.value }) });
    open.value = true;
    await flush();
    expect(api.options).toHaveBeenCalledWith('users', '', 'handle');
    expect(await choices(document.querySelector('.ant-modal .ant-select')!)).toEqual(['张三 (20)']);
  });
  it.each(['0', ''])('shows a placeholder for the empty delegate value %j', async (value) => {
    const host = await mount(ActorSelect, { value });
    expect(host.querySelector('.ant-select-selection-item')).toBeNull();
    expect(host.querySelector('.ant-select-selection-placeholder')?.textContent).toBe(
      labels.selectUsers,
    );
  });
  it('keeps a missing nonzero delegate reference visible as its original ID', async () => {
    const id = '90071992547409931';
    const host = await mount(ActorSelect, { value: id });
    expect(host.querySelector('.ant-select-selection-item')?.textContent).toBe(id);
  });
  it('keeps private scope by default and sends the typed keyword', async () => {
    const host = await mount(Instances);
    expect(host.textContent).not.toContain('管理视角');
    const input = host.querySelector<HTMLInputElement>(
      'input[placeholder="搜索编号、标题或业务编号"]',
    )!;
    input.value = 'FLOW-precise';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    button(host, 'common.search').click();
    await flush();
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({ view: 'related', keyword: 'FLOW-precise', page: 1 }),
    );
  });
  it('starts only the authorized published form and keeps 64-bit ids as strings', async () => {
    const def = {
      id: '90071992547409932',
      name: '请假申请',
      code: 'leave',
      category: '人事',
      description: '申请请假',
      config: { fields: [], steps: [] },
    };
    api.definitions.mockResolvedValue({ items: [def], total: 1 });
    api.definition.mockResolvedValue({ definition: def, versions: [] });
    api.start.mockResolvedValue({ id: '90071992547409933' });
    api.detail.mockResolvedValue({
      instance: {
        id: '90071992547409933',
        initiatorId: '90071992547409931',
        status: 'running',
        title: '请假申请',
        stepIndex: 0,
        round: 1,
      },
      config: def.config,
      formData: {},
      progress: [],
      tasks: [],
      events: [],
      canManage: false,
    });
    const host = await mount(Launch);
    button(host, '发起流程').click();
    await flush();
    expect(api.definition).toHaveBeenCalledWith(def.id, true);
    button(document.body, '提交申请').click();
    await flush();
    expect(api.start).toHaveBeenCalledWith(
      expect.objectContaining({
        definitionId: def.id,
        title: '请假申请',
        priority: 'normal',
        requestKey: expect.any(String),
        formData: {},
      }),
    );
  });
  it('offers future range shortcuts for the delegation period and saves the chosen one', async () => {
    api.delegation.mockResolvedValue({
      delegateId: '',
      startsAt: '',
      endsAt: '',
      enabled: false,
      revision: 0,
    });
    const open = ref(false);
    await mount({
      render: () =>
        h(Delegation, {
          open: open.value,
          'onUpdate:open': (value: boolean) => (open.value = value),
        }),
    });
    open.value = true;
    await flush();
    const input = document.querySelector<HTMLInputElement>('.ant-modal .ant-picker input')!;
    expect(await openPickerPresets(input)).toEqual([
      'core.datePicker.next7Days',
      'core.datePicker.next1Month',
      'core.datePicker.next3Months',
      'core.datePicker.next6Months',
      'core.datePicker.next1Year',
    ]);
    [...document.querySelectorAll<HTMLElement>('.ant-picker-presets li')]
      .find((item) => item.textContent?.trim() === 'core.datePicker.next1Month')!
      .click();
    await flush();
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();
    const { startsAt, endsAt } = api.saveDelegation.mock.calls[0]![0];
    expect(startsAt).toMatch(RFC3339_WITH_OFFSET);
    expect(dayjs(endsAt).diff(dayjs(startsAt), 'month')).toBe(1);
  });
  it('offers the shared date shortcuts for datetime form fields', async () => {
    const host = await mount(FlowForm, {
      fields: [{ key: 'dueAt', label: '截止时间', required: false, type: 'datetime' }],
      value: {},
    });
    expect(
      await openPickerPresets(host.querySelector<HTMLInputElement>('.ant-picker input')!),
    ).toEqual([
      'core.datePicker.yesterday',
      'core.datePicker.today',
      'core.datePicker.tomorrow',
      'core.datePicker.after7Days',
      'core.datePicker.after1Month',
      'core.datePicker.after3Months',
      'core.datePicker.after6Months',
      'core.datePicker.after1Year',
    ]);
  });
});
