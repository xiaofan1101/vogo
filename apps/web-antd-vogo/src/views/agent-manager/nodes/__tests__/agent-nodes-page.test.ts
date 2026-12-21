import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import NodesPage from '../index.vue';

const api = vi.hoisted(() => ({
  connections: vi.fn(),
  drain: vi.fn(),
  environments: vi.fn(),
  nodes: vi.fn(),
}));
const route = vi.hoisted(() => ({
  query: {} as Record<string, string>,
  path: '/agent-manager/nodes',
  fullPath: '/agent-manager/nodes',
}));
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({ replace: vi.fn() }) }));
vi.mock('#/api/agent-manager', () => ({
  approveAgentNodeApi: vi.fn(),
  deleteAgentNodeApi: vi.fn(),
  drainAgentNodeApi: api.drain,
  getAgentConnectionsApi: api.connections,
  getAgentNodesApi: api.nodes,
  getRuntimeEnvironmentOptionsApi: api.environments,
  setAgentNodeStatusApi: vi.fn(),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.default?.()]);
    },
  },
}));

const cleanup: (() => void)[] = [];
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  route.query = {};
});

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(NodesPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function rowCells() {
  const headers = [...document.querySelectorAll('.ant-table-thead th')].map(
    (cell) => cell.textContent?.trim() ?? '',
  );
  const cells = [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')[0]!.children];
  return Object.fromEntries(headers.map((title, index) => [title, cells[index]?.textContent]));
}

function agentNode(overrides: Record<string, unknown>) {
  return {
    agentId: 'agent-1',
    agentType: 'task',
    capabilities: [],
    configRevision: '7',
    drainRequested: false,
    environmentCode: 'production',
    environmentId: 'env-1',
    environmentName: 'Production',
    id: 'node-1',
    labels: {},
    machineId: 'machine-1',
    name: 'Agent 1',
    status: 'online',
    ...overrides,
  };
}

function rowButton(label: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('.ant-table-tbody button')].find(
    (button) => button.textContent?.trim() === label,
  );
}

describe('agent nodes page', () => {
  it('limits the initial task configuration lookup to its environment', async () => {
    route.query = { environmentId: '9000000000313000001', agentType: 'task' };
    api.environments.mockResolvedValue({ items: [] });
    api.connections.mockResolvedValue({ items: [] });
    api.nodes.mockResolvedValue({ items: [], total: 0 });
    await mountPage();
    expect(api.nodes).toHaveBeenCalledTimes(1);
    expect(api.nodes).toHaveBeenCalledWith(expect.objectContaining(route.query));
    expect(document.body.textContent).toContain('task-center.configuration.noNodes');
  });
  it('shows the configuration revision each Agent last acknowledged', async () => {
    api.environments.mockResolvedValue({ items: [] });
    api.connections.mockResolvedValue({ items: [] });
    api.nodes.mockResolvedValue({ items: [agentNode({})], total: 1 });

    await mountPage();

    expect(rowCells()['agent-manager.configuration.revision']?.trim()).toBe('7');
  });

  // 修复前按状态是否“排空中”切换按钮：Agent 自己停机排空时也显示“恢复”，点了会给正在停机的进程下发恢复。
  it('offers drain, not resume, for an Agent that is draining on its own', async () => {
    api.environments.mockResolvedValue({ items: [] });
    api.connections.mockResolvedValue({ items: [] });
    api.nodes.mockResolvedValue({
      items: [agentNode({ drainRequested: false, status: 'draining' })],
      total: 1,
    });
    api.drain.mockResolvedValue({});

    await mountPage();

    expect(rowButton('agent-manager.nodes.resume')).toBeUndefined();
    rowButton('agent-manager.nodes.drain')!.click();
    await flush();
    expect(api.drain).toHaveBeenCalledWith('node-1', true);
  });

  it('offers resume for an Agent an admin drained', async () => {
    api.environments.mockResolvedValue({ items: [] });
    api.connections.mockResolvedValue({ items: [] });
    api.nodes.mockResolvedValue({
      items: [agentNode({ drainRequested: true, status: 'offline' })],
      total: 1,
    });
    api.drain.mockResolvedValue({});

    await mountPage();

    rowButton('agent-manager.nodes.resume')!.click();
    await flush();
    expect(api.drain).toHaveBeenCalledWith('node-1', false);
  });
});
