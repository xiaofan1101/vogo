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
const access = vi.hoisted(() => ({ denied: [] as string[] }));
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
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => !access.denied.includes(code)),
  }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key} ${Object.values(params).join('/')}` : key,
}));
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
  access.denied = [];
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

function rowCells(row = 0) {
  const headers = [...document.querySelectorAll('.ant-table-thead th')].map(
    (cell) => cell.textContent?.trim() ?? '',
  );
  const cells = [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')[row]!.children];
  return Object.fromEntries(
    headers.map((title, index) => [title, cells[index]?.textContent?.replaceAll(/\s+/g, ' ')]),
  );
}

function agentNode(overrides: Record<string, unknown>) {
  return {
    agentId: 'agent-1',
    agentType: 'task',
    capabilities: [],
    configRevision: '7',
    currentConfigRevision: '7',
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

  // 修复前列表只有启停开关：在线、离线、排空中的节点看起来一样，配置没更新的也看不出来。
  it('shows the run status and marks connected Agents on an old configuration', async () => {
    api.environments.mockResolvedValue({ items: [] });
    api.connections.mockResolvedValue({ items: [] });
    api.nodes.mockResolvedValue({
      items: [
        agentNode({ configRevision: '9', currentConfigRevision: '10' }),
        agentNode({ id: 'node-2', status: 'draining' }),
        agentNode({
          configRevision: '9',
          currentConfigRevision: '10',
          id: 'node-3',
          status: 'offline',
        }),
        agentNode({
          configRevision: '0',
          currentConfigRevision: '10',
          id: 'node-4',
          status: 'pending',
        }),
      ],
      total: 4,
    });

    await mountPage();

    const rows = [0, 1, 2, 3].map((row) => {
      const cells = rowCells(row);
      return [
        cells['agent-manager.nodes.runStatus']?.trim(),
        cells['agent-manager.configuration.revision']?.trim(),
      ];
    });
    expect(rows).toEqual([
      ['agent-manager.status.online', '9 agent-manager.nodes.configBehind 10'],
      ['agent-manager.status.draining', '7'],
      ['agent-manager.status.offline', '9'],
      ['agent-manager.status.pending', '0'],
    ]);
    expect(rowCells(3)['agent-manager.common.status']?.trim()).toBe('-');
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

  // 修复前后一行覆盖前一行，只剩一个 Server 节点上的通道，分母又取实际连上的数：
  // 6 条通道断了 2 条、分在两个节点上时显示成绿色的「1/1」。
  it('counts the channels of an Agent across every Server node and out of all six', async () => {
    const agent = {
      agentId: 'agent-1',
      agentType: 'task',
      environmentCode: 'production',
      environmentId: 'env-1',
      machineId: 'machine-1',
      nodeId: 'node-1',
      protocolVersion: '1',
    };
    const channel = (name: string, connectedAt: string) => ({
      channel: name,
      connected: true,
      connectedAt,
    });
    api.environments.mockResolvedValue({ items: [] });
    api.nodes.mockResolvedValue({ items: [agentNode({})], total: 1 });
    api.connections.mockResolvedValue({
      items: [
        {
          ...agent,
          channels: [
            channel('control', '2026-12-22T08:00:00Z'),
            channel('log', '2026-12-22T08:00:00Z'),
            channel('task', '2026-12-22T08:00:00Z'),
          ],
          serverNode: 'server-a',
        },
        {
          ...agent,
          // task 在两个节点上各有一条：旧连接还没超时，只算一条通道。
          channels: [
            channel('report', '2026-12-22T07:00:00Z'),
            channel('task', '2026-12-22T07:00:00Z'),
          ],
          serverNode: 'server-b',
        },
      ],
    });

    await mountPage();

    expect(rowCells()['agent-manager.nodes.connection']?.trim()).toBe(
      'agent-manager.nodes.channelsConnected 4/6',
    );
    expect(document.querySelector('.ant-table-row .ant-tag-orange')).not.toBeNull();
    // 只查这一页的节点，不把全租户的连接都读回来。
    expect(api.connections).toHaveBeenCalledExactlyOnceWith(['node-1']);

    document.querySelector<HTMLButtonElement>('.ant-table-row-expand-icon')!.click();
    await flush();
    const rows = [
      ...document.querySelectorAll('.ant-table-expanded-row .ant-table-tbody tr.ant-table-row'),
    ].map((row) => [...row.children].slice(0, 3).map((cell) => cell.textContent?.trim()));
    const connected = 'agent-manager.nodes.connected';
    const disconnected = 'agent-manager.nodes.disconnected';
    expect(rows).toEqual([
      ['control', connected, 'server-a'],
      ['task', connected, 'server-a'],
      ['task', connected, 'server-b'],
      ['report', connected, 'server-b'],
      ['log', connected, 'server-a'],
      ['config', disconnected, '-'],
      ['diagnostic', disconnected, '-'],
    ]);
  });

  it('does not request connections without the connection permission', async () => {
    access.denied = ['agent-manager:connection:list'];
    api.environments.mockResolvedValue({ items: [] });
    api.nodes.mockResolvedValue({ items: [agentNode({})], total: 1 });

    await mountPage();

    expect(api.connections).not.toHaveBeenCalled();
    expect(rowCells()['agent-manager.nodes.connection']?.trim()).toBe('-');
  });
});
