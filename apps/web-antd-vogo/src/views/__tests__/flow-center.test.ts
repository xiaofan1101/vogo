import type { Component } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import labels from '../../locales/langs/zh-CN/flow-center.json';
import ActorSelect from '../flow-center/components/actor-select.vue';
import Instances from '../flow-center/instances.vue';
import Runtime from '../flow-center/runtime.vue';
import Launch from '../flow-center/start.vue';
const api = vi.hoisted(() => ({
  list: vi.fn(),
  definitions: vi.fn(),
  definition: vi.fn(),
  start: vi.fn(),
  detail: vi.fn(),
  runtime: vi.fn(),
  saveRuntime: vi.fn(),
  manage: false,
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
  getFlowRuntimeApi: api.runtime,
  saveFlowRuntimeApi: api.saveRuntime,
  getFlowOptionsApi: vi.fn(async () => ({ items: [] })),
  getFlowDelegationApi: vi.fn(),
  saveFlowDelegationApi: vi.fn(),
  actFlowApi: vi.fn(),
}));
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
  api.runtime.mockResolvedValue({
    enabled: true,
    maxActive: 50,
    defaultDueHours: 24,
    reminderMinutes: 240,
    historyDays: 180,
    timeoutEnabled: true,
    revision: 9,
  });
});
afterEach(() => {
  clean.splice(0).forEach((fn) => fn());
  document.body.innerHTML = '';
});
describe('Flow center', () => {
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
    button(host, '搜索').click();
    await flush();
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({ view: 'related', keyword: 'FLOW-precise', page: 1 }),
    );
  });
  it('keeps runtime settings read only without management permission', async () => {
    const host = await mount(Runtime);
    expect([...host.querySelectorAll('button')].some((b) => b.textContent?.trim() === '保存')).toBe(
      false,
    );
    expect(host.querySelector<HTMLInputElement>('input')?.disabled).toBe(true);
  });
  it('saves runtime revision for concurrent editing protection', async () => {
    api.manage = true;
    api.saveRuntime.mockResolvedValue({});
    const host = await mount(Runtime);
    button(host, '保存').click();
    await flush();
    expect(api.saveRuntime).toHaveBeenCalledWith(
      expect.objectContaining({ revision: 9, maxActive: 50, historyDays: 180 }),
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
});
