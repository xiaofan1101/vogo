import type { Component, Slots } from 'vue';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import labels from '../../../locales/langs/zh-CN/flow-center.json';
import Designer from '../components/designer.vue';
import Detail from '../components/instance-detail.vue';
import Health from '../health.vue';
import Launch from '../start.vue';

const api = vi.hoisted(() => ({
  act: vi.fn(),
  create: vi.fn(),
  definition: vi.fn(),
  definitions: vi.fn(),
  detail: vi.fn(),
  health: vi.fn(),
  options: vi.fn(),
  selected: vi.fn(),
  update: vi.fn(),
  codes: [] as string[],
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup:
      (_: unknown, { slots }: { slots: Slots }) =>
      () =>
        h('main', [slots.search?.(), slots.default?.()]),
  },
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.includes(code)),
  }),
}));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { userId: '7' } }) }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, string>) =>
    key === 'core.text.withNote'
      ? `${params?.text}（${params?.note}）`
      : labels[key.replace('flow-center.', '') as keyof typeof labels] || key,
}));
vi.mock('#/api/flow-center', () => ({
  actFlowApi: api.act,
  createFlowDefinitionApi: api.create,
  getFlowDefinitionApi: api.definition,
  getFlowDefinitionsApi: api.definitions,
  getFlowDetailApi: api.detail,
  getFlowHealthApi: api.health,
  getFlowOptionsApi: api.options,
  getSelectedFlowOptionsApi: api.selected,
  updateFlowDefinitionApi: api.update,
}));

const clean: (() => void)[] = [];
async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
async function mount(component: Component) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(component);
  // 接口失败由请求层提示，页面不处理；这里吞掉，免得当成未捕获的错误。
  app.config.errorHandler = () => {};
  app.use(Antd);
  app.mount(host);
  clean.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}
function button(label: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.replaceAll(/\s/g, '') === label,
  );
}
/** 返回一个由测试决定何时完成的响应。 */
function pending<T>() {
  let finish: (value: T) => void = () => {};
  const response = new Promise<T>((resolve) => {
    finish = resolve;
  });
  return { finish, response };
}
function instance(id: string, title: string, extra: Record<string, unknown> = {}) {
  return {
    instance: {
      id,
      title,
      initiatorId: '7',
      status: 'running',
      priority: 'normal',
      revision: 2,
      stepIndex: 0,
      round: 1,
      ...extra,
    },
    config: { fields: [], steps: [] },
    formData: {},
    tasks: [],
    events: [],
    pendingTasks: [],
    canManage: false,
    blockedReason: '',
  };
}
async function openDetail(first: string) {
  const open = ref(false);
  const id = ref(first);
  await mount({
    render: () =>
      h(Detail, {
        id: id.value,
        open: open.value,
        'onUpdate:open': (value: boolean) => (open.value = value),
      }),
  });
  open.value = true;
  await flush();
  return { id, open };
}
function definition(extra: Record<string, unknown> = {}) {
  return {
    definition: {
      id: '9',
      name: '请假',
      code: 'leave',
      category: '',
      description: '',
      enabled: true,
      revision: 1,
      publishedVersionId: '0',
      updatedAt: '',
      roleIds: [],
      config: { fields: [], steps: [] },
      ...extra,
    },
    versions: [],
  };
}
async function mountDesigner() {
  const open = ref(false);
  const id = ref('');
  await mount({
    render: () =>
      h(Designer, {
        id: id.value,
        open: open.value,
        'onUpdate:open': (value: boolean) => (open.value = value),
      }),
  });
  return async (next: string) => {
    open.value = false;
    await flush();
    id.value = next;
    open.value = true;
    await flush();
  };
}
async function openDesigner(extra: Record<string, unknown>) {
  api.definition.mockResolvedValue(definition(extra));
  const show = await mountDesigner();
  await show('9');
}
const designerTitle = () => document.querySelector('.ant-drawer-title')?.textContent;
const designerName = () =>
  document.querySelector<HTMLInputElement>('.ant-drawer-body input[type="text"]');
async function openSelect(select: Element) {
  select
    .querySelector('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  const dropdown = [
    ...document.querySelectorAll('.ant-select-dropdown:not(.ant-select-dropdown-hidden)'),
  ].at(-1)!;
  return [...dropdown.querySelectorAll<HTMLElement>('.ant-select-item-option')];
}
const texts = (nodes: Iterable<Element>) => [...nodes].map((node) => node.textContent?.trim());

beforeEach(() => {
  vi.clearAllMocks();
  api.codes = ['flow:start', 'flow:definition:list'];
  api.options.mockResolvedValue({ items: [] });
  api.selected.mockResolvedValue({ items: [] });
});
afterEach(() => {
  clean.splice(0).forEach((fn) => fn());
  document.body.innerHTML = '';
});

it('keeps the runtime issues when the slower definition check returns later', async () => {
  const definitions = pending<unknown>();
  api.health.mockImplementation(({ view }: { view: string }) =>
    view === 'definitions'
      ? definitions.response
      : Promise.resolve({
          items: [{ id: '2', name: '实例乙', kind: 'runtime', message: '1个任务已超时' }],
          total: 1,
        }),
  );
  const host = await mount(Health);
  [...host.querySelectorAll<HTMLElement>('.ant-tabs-tab-btn')]
    .find((tab) => tab.textContent === '运行问题')!
    .click();
  await flush();
  definitions.finish({
    items: [{ id: '1', name: '定义甲', kind: 'definition', message: '配置缺失' }],
    total: 1,
  });
  await flush();
  const list = host.querySelector('.ant-list')!;
  expect(list.textContent).toContain('实例乙');
  expect(list.textContent).not.toContain('定义甲');
  expect(list.querySelector('.ant-tag')?.textContent?.trim()).toBe('运行问题');
});

it('ignores a slower earlier search on the launch page', async () => {
  const flow = (id: string, name: string) => ({
    id,
    name,
    code: id,
    category: '',
    description: '',
  });
  const earlier = pending<unknown>();
  api.definitions
    .mockReturnValueOnce(earlier.response)
    .mockResolvedValue({ items: [flow('2', '报销')], total: 1 });
  const host = await mount(Launch);
  host
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  await flush();
  earlier.finish({ items: [flow('1', '请假')], total: 1 });
  await flush();
  expect(texts(host.querySelectorAll('article h2'))).toEqual(['报销']);
});

it('never shows or acts on the previous request while another one fails to load', async () => {
  api.detail.mockImplementation((id: string) =>
    id === 'A' ? Promise.resolve(instance('A', '实例甲')) : Promise.reject(new Error('forbidden')),
  );
  const ignore = () => {};
  process.on('unhandledRejection', ignore);
  clean.push(() => process.off('unhandledRejection', ignore));
  const { id, open } = await openDetail('A');
  expect(document.querySelector('.ant-drawer h2')?.textContent).toBe('实例甲');
  expect(button('撤回申请')).toBeDefined();

  open.value = false;
  await flush();
  id.value = 'B';
  open.value = true;
  await flush();

  expect(document.querySelector('.ant-drawer h2')).toBeNull();
  expect(button('撤回申请')).toBeUndefined();
});

it('shows the request opened last when the earlier one answers later', async () => {
  const slow = pending<unknown>();
  api.detail.mockImplementation((id: string) =>
    id === 'A' ? slow.response : Promise.resolve(instance('B', '实例乙')),
  );
  const { id, open } = await openDetail('A');
  open.value = false;
  await flush();
  id.value = 'B';
  open.value = true;
  await flush();
  slow.finish(instance('A', '实例甲'));
  await flush();
  expect(document.querySelector('.ant-drawer h2')?.textContent).toBe('实例乙');
  button('撤回申请')!.click();
  await flush();
  document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
  expect(api.act).toHaveBeenCalledWith(expect.objectContaining({ action: 'cancel', id: 'B' }));
});

it('shows why a request is blocked', async () => {
  api.detail.mockResolvedValue({
    ...instance('A', '实例甲', { status: 'blocked' }),
    blockedReason: '表单没有命中任何审批节点',
  });
  await openDetail('A');
  expect(document.querySelector('.ant-alert-message')?.textContent).toBe(
    '表单没有命中任何审批节点',
  );
});

const task = (id: string, extra: Record<string, unknown>) => ({
  id,
  stepIndex: 0,
  stepName: '会签',
  round: 1,
  assigneeId: '9',
  assigneeName: '李四',
  originalUserId: '9',
  kind: 'approval',
  status: 'pending',
  dueAt: '',
  completedAt: '',
  ...extra,
});

it('lets a manager reassign the task of someone who can no longer act', async () => {
  api.options.mockResolvedValue({ items: [{ id: '20', name: '张三' }] });
  api.detail.mockResolvedValue({
    ...instance('A', '实例甲', { initiatorId: '8' }),
    canManage: true,
    unavailableTasks: [task('31', {})],
  });
  await openDetail('A');
  expect(document.querySelector('.ant-alert-description')?.textContent).toContain('会签 · 李四');
  button('改派')!.click();
  await flush();
  const modal = document.querySelector('.ant-modal')!;
  const [option] = await openSelect(modal.querySelector('.ant-select')!);
  option!.click();
  const comment = modal.querySelector('textarea')!;
  comment.value = '原审批人离职';
  comment.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
  modal.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
  expect(api.act).toHaveBeenCalledWith(
    expect.objectContaining({
      action: 'reassign',
      comment: '原审批人离职',
      id: 'A',
      targetUserId: '20',
      taskId: '31',
    }),
  );
});

it('tells a manager to ask someone else about their own request', async () => {
  api.detail.mockResolvedValue({
    ...instance('A', '实例甲'),
    canManage: true,
    unavailableTasks: [task('31', {})],
  });
  await openDetail('A');
  expect(button('改派')).toBeUndefined();
  expect(document.querySelector('.ant-alert-description')?.textContent).toContain(
    '不能改派自己发起的申请，请让其他管理员处理',
  );
});

it.each([
  { by: '8', offered: true, status: 'blocked', stepIndex: 0, title: 'on an approval step' },
  { by: '8', offered: false, status: 'blocked', stepIndex: 1, title: 'without a matching step' },
  { by: '8', offered: false, status: 'running', stepIndex: 0, title: 'while everyone can act' },
  { by: '7', offered: false, status: 'blocked', stepIndex: 0, title: "the manager's own request" },
])('offers reassigning the whole step only when it is blocked: $title', async (state) => {
  const { by, offered, status, stepIndex } = state;
  api.detail.mockResolvedValue({
    ...instance('A', '实例甲', { initiatorId: by, status, stepIndex }),
    config: { fields: [], steps: [{ key: 'both', name: '会签', kind: 'approval', mode: 'all' }] },
    canManage: true,
    unavailableTasks: [],
  });
  await openDetail('A');
  expect(!!button('改派')).toBe(offered);
});

it('lets a CC recipient without the handle permission mark it as read', async () => {
  api.detail.mockResolvedValue({
    ...instance('A', '实例甲'),
    pendingTasks: [
      task('41', { assigneeId: '7', kind: 'cc' }),
      task('42', { assigneeId: '7', kind: 'approval' }),
    ],
  });
  await openDetail('A');
  expect(button('同意')).toBeUndefined();
  button('标为已阅')!.click();
  await flush();
  document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
  expect(api.act).toHaveBeenCalledWith(expect.objectContaining({ action: 'read', taskId: '41' }));
});

it('opens a runtime issue and falls back to the last page once the current one is empty', async () => {
  api.codes.push('flow:instance:manage');
  const issue = (id: string) => ({ id, name: `实例${id}`, kind: 'runtime', message: '已超时' });
  let handled = false;
  api.health.mockImplementation(({ page, view }: { page: number; view: string }) => {
    if (view === 'definitions') return Promise.resolve({ items: [], total: 0 });
    if (page === 1) return Promise.resolve({ items: [issue('1')], total: handled ? 10 : 11 });
    return Promise.resolve({ items: handled ? [] : [issue('11')], total: handled ? 10 : 11 });
  });
  api.detail.mockResolvedValue({ ...instance('11', '实例11'), canManage: true });
  const host = await mount(Health);
  [...host.querySelectorAll<HTMLElement>('.ant-tabs-tab-btn')]
    .find((tab) => tab.textContent === '运行问题')!
    .click();
  await flush();
  host.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
  await flush();
  expect(host.querySelector('.ant-list')?.textContent).toContain('实例11');
  button('详情')!.click();
  await flush();
  expect(api.detail).toHaveBeenCalledWith('11', expect.anything());

  handled = true;
  button('管理终止')!.click();
  await flush();
  document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
  expect(host.querySelector('.ant-list')?.textContent).toContain('实例1');
  expect(host.querySelector('.ant-pagination-item-active')?.textContent).toBe('1');
});

it('shows role names to read-only viewers and marks the inactive ones', async () => {
  api.selected.mockResolvedValue({
    items: [
      { id: '55', name: '财务', inactive: false },
      { id: '56', name: '旧部门', inactive: true },
    ],
  });
  await openDesigner({ roleIds: ['55', '56'] });
  expect(api.selected).toHaveBeenCalledWith('roles', ['55', '56']);
  expect(texts(document.querySelectorAll('.ant-select-selection-item-content'))).toEqual([
    '财务 (55)',
    '旧部门 (56)（已失效）',
  ]);
  expect(document.querySelector('.ant-select')!.classList).toContain('ant-select-disabled');
});

it('offers only possible values when a condition compares a switch field', async () => {
  api.codes.push('flow:definition:manage');
  await openDesigner({
    config: {
      fields: [
        { key: 'amount', label: '金额', type: 'integer', required: false },
        { key: 'urgent', label: '加急', type: 'boolean', required: false },
      ],
      steps: [
        {
          key: 'review',
          name: '审核',
          kind: 'approval',
          mode: 'any',
          assigneeType: 'users',
          userIds: [],
          roleIds: [],
          dueHours: 0,
          condition: { field: 'amount', operator: 'gt', value: '100' },
        },
      ],
    },
  });
  [...document.querySelectorAll<HTMLElement>('.ant-tabs-tab-btn')]
    .find((tab) => tab.textContent === '流程设计')!
    .click();
  await flush();
  const selects = () => [
    ...document.querySelectorAll('.ant-tabs-tabpane-active .ant-select:not(.ant-select-multiple)'),
  ];
  const [field] = selects();
  const fields = await openSelect(field!);
  fields.find((item) => item.textContent === '加急')!.click();
  await flush();

  const [, operator, value] = selects();
  expect(operator!.querySelector('.ant-select-selection-item')?.textContent).toBe('等于');
  expect(texts(await openSelect(operator!))).toEqual(['等于', '不等于']);
  expect(texts(await openSelect(value!))).toEqual(['是', '否']);
});

it('shows a stored condition value the field cannot have as not selected', async () => {
  await openDesigner({
    config: {
      fields: [{ key: 'urgent', label: '加急', type: 'boolean', required: false }],
      steps: [
        {
          key: 'review',
          name: '审核',
          kind: 'approval',
          mode: 'any',
          assigneeType: 'users',
          userIds: [],
          roleIds: [],
          dueHours: 0,
          condition: { field: 'urgent', operator: 'eq', value: '是' },
        },
      ],
    },
  });
  [...document.querySelectorAll<HTMLElement>('.ant-tabs-tab-btn')]
    .find((tab) => tab.textContent === '流程设计')!
    .click();
  await flush();
  const value = [
    ...document.querySelectorAll('.ant-tabs-tabpane-active .ant-select:not(.ant-select-multiple)'),
  ].at(-1)!;
  expect(value.querySelector('.ant-select-selection-item')).toBeNull();
  expect(value.querySelector('.ant-select-selection-placeholder')?.textContent).toBe('比较值');
});

it('shows nothing to edit when a flow fails to load, not the flow opened before', async () => {
  api.codes.push('flow:definition:manage', 'flow:definition:publish');
  const show = await mountDesigner();
  api.definition.mockResolvedValueOnce(definition({ id: '1', name: '流程甲' }));
  await show('1');
  expect(designerName()?.value).toBe('流程甲');

  const ignore = () => {};
  process.on('unhandledRejection', ignore);
  clean.push(() => process.off('unhandledRejection', ignore));
  api.definition.mockRejectedValueOnce(new Error('network'));
  await show('2');

  expect(designerTitle()).not.toContain('流程甲');
  expect(designerName()).toBeNull();
  expect(button('保存草稿')!.disabled).toBe(true);
  expect(button('发布')!.disabled).toBe(true);
});

it('keeps the flow opened last when an earlier one loads later', async () => {
  const slow = pending<unknown>();
  const show = await mountDesigner();
  api.definition.mockReturnValueOnce(slow.response);
  await show('1');
  api.definition.mockResolvedValueOnce(definition({ id: '2', name: '流程乙' }));
  await show('2');
  slow.finish(definition({ id: '1', name: '流程甲' }));
  await flush();
  expect(designerTitle()).toBe('流程乙');
});

it('keeps the flow opened last when saving an earlier one finishes later', async () => {
  api.codes.push('flow:definition:manage');
  const slow = pending<unknown>();
  api.update.mockReturnValueOnce(slow.response);
  api.definition.mockImplementation((id: string) =>
    Promise.resolve(definition({ id, name: id === '1' ? '流程甲' : '流程乙' })),
  );
  const show = await mountDesigner();
  await show('1');
  const name = designerName()!;
  name.value = '流程甲改名';
  name.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
  button('保存草稿')!.click();
  await flush();
  expect(api.update).toHaveBeenCalledWith(expect.objectContaining({ id: '1' }));

  await show('2');
  slow.finish({ id: '1' });
  await flush();
  expect(designerTitle()).toBe('流程乙');
  expect(designerName()?.value).toBe('流程乙');
});

it('does not offer date and time fields as conditions', async () => {
  api.codes.push('flow:definition:manage');
  await openDesigner({
    config: {
      fields: [
        { key: 'amount', label: '金额', type: 'integer', required: false },
        { key: 'leaveAt', label: '请假时间', type: 'datetime', required: false },
      ],
      steps: [
        {
          key: 'review',
          name: '审核',
          kind: 'approval',
          mode: 'any',
          assigneeType: 'users',
          userIds: [],
          roleIds: [],
          dueHours: 0,
          condition: { field: 'leaveAt', operator: 'eq', value: '2026-12-22' },
        },
      ],
    },
  });
  [...document.querySelectorAll<HTMLElement>('.ant-tabs-tab-btn')]
    .find((tab) => tab.textContent === '流程设计')!
    .click();
  await flush();
  const field = document.querySelector(
    '.ant-tabs-tabpane-active .ant-select:not(.ant-select-multiple)',
  )!;
  // 已经存了日期时间条件的显示为没选，要重新选。
  expect(field.querySelector('.ant-select-selection-item')).toBeNull();
  expect(texts(await openSelect(field))).toEqual(['金额']);
});
