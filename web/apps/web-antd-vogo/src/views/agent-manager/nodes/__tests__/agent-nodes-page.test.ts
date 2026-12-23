import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import NodesPage from '../index.vue';

const api = vi.hoisted(() => ({
  connections: vi.fn(),
  drain: vi.fn(),
  environments: vi.fn(),
  nodes: vi.fn(),
  resources: vi.fn(),
  running: vi.fn(),
}));
const access = vi.hoisted(() => ({ denied: [] as string[] }));
const charts = vi.hoisted(() => new Map<string, { at: string; value: null | number }[]>());
vi.mock('#/components/node-resources/trend-chart.vue', () => ({
  default: {
    props: ['format', 'points', 'range', 'title'],
    setup: (props: { points: { at: string; value: null | number }[]; title: string }) => () => {
      charts.set(props.title, props.points);
      return h('i', props.title);
    },
  },
}));
const route = vi.hoisted(() => ({
  query: {} as Record<string, string>,
  path: '/agent-manager/nodes',
  fullPath: '/agent-manager/nodes',
}));
const push = vi.hoisted(() => vi.fn());
vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push, replace: vi.fn() }),
}));
vi.mock('#/api/job-center', () => ({ getNodeRunningExecutionsApi: api.running }));
vi.mock('#/api/agent-manager', () => ({
  approveAgentNodeApi: vi.fn(),
  deleteAgentNodeApi: vi.fn(),
  drainAgentNodeApi: api.drain,
  getAgentConnectionsApi: api.connections,
  getAgentNodeResourcesApi: api.resources,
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
  charts.clear();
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

const GIB = 1024 ** 3;
const trendPoint = {
  goroutines: 40,
  hostCpuPercent: 37.5,
  hostDiskPercent: 95.8,
  hostMemoryPercent: 25,
  processCpuPercent: 1,
  processMemory: String(GIB / 4),
};
const resources = {
  points: [
    { ...trendPoint, at: '2026-12-23T07:00:00Z' },
    {
      at: '2026-12-23T08:00:00Z',
      goroutines: null,
      hostCpuPercent: null,
      hostDiskPercent: null,
      hostMemoryPercent: null,
      processCpuPercent: null,
      processMemory: null,
    },
  ],
  range: '24h',
  collectedAt: '2026-12-23T08:00:00Z',
  disks: [
    {
      device: '/dev/sda1',
      fsType: 'ext4',
      mountPoint: '/',
      total: String(100 * GIB),
      used: String(91 * GIB),
      usedPercent: 95.8,
    },
  ],
  disksAt: '2026-12-23T08:00:00Z',
  hostCpuPercent: 37.5,
  hostMemoryTotal: String(8 * GIB),
  hostMemoryUsed: String(2 * GIB),
  processCpuPercent: null,
  processMemory: String(GIB / 4),
  stale: false,
};

async function openDetail() {
  rowButton('operations.common.detail')!.click();
  await flush();
}

function drawerText(name: string) {
  return document
    .querySelector(`.ant-drawer [data-test="${name}"]`)
    ?.textContent?.replaceAll(/\s+/g, ' ');
}

describe('agent node detail', () => {
  beforeEach(() => {
    api.environments.mockResolvedValue({ items: [] });
    api.connections.mockResolvedValue({ items: [] });
    api.nodes.mockResolvedValue({ items: [agentNode({})], total: 1 });
    api.resources.mockResolvedValue(resources);
    api.running.mockResolvedValue({
      hidden: 2,
      items: [
        {
          durationMs: 90_000,
          executionId: '9001',
          handlerType: 'http',
          id: '1',
          jobName: 'Nightly sync',
          shardIndex: 3,
          startedAt: '2026-12-23T07:58:30Z',
          status: 'running',
        },
      ],
      total: 1,
    });
  });

  it('shows the machine, the process, its disks and what it is running', async () => {
    await mountPage();
    await openDetail();

    expect(api.resources).toHaveBeenCalledExactlyOnceWith('node-1', '24h');
    const host = drawerText('agent-node-resources');
    expect(host).toContain('37.5%');
    expect(host).toContain('2.00 GB / 8.00 GB (25.0%)');
    expect(host).toContain('256.00 MB');
    // 进程 CPU 没采到时显示「—」，不显示 0。
    expect(host).toContain('monitor-dashboard.processCpu—');
    expect(drawerText('agent-node-stale')).toBeUndefined();
    expect(drawerText('node-disks')).toContain('/dev/sda1');
    expect(drawerText('node-disks')).toContain('95.8%');

    expect(api.running).toHaveBeenCalledExactlyOnceWith({
      keyword: undefined,
      nodeId: 'node-1',
      page: 1,
      pageSize: 10,
      status: undefined,
    });
    const running = drawerText('agent-node-running');
    expect(running).toContain('Nightly sync');
    expect(running).toContain('#3');
    expect(running).toContain('1.5 min');
    expect(running).toContain('node-resources.hiddenTasks 2');
    [...document.querySelectorAll<HTMLButtonElement>('.ant-drawer .ant-btn-link')]
      .find((button) => button.textContent?.includes('9001'))!
      .click();
    expect(push).toHaveBeenCalledWith({
      path: '/task-center/executions',
      query: { executionId: '9001' },
    });
  });

  // 运行中任务由每种 Agent 自己提供，别的类型不能拿任务中心的任务来凑。
  it('leaves out running tasks for other Agent types and without the permission', async () => {
    api.nodes.mockResolvedValue({ items: [agentNode({ agentType: 'backup' })], total: 1 });
    await mountPage();
    await openDetail();
    expect(drawerText('agent-node-resources')).toContain('37.5%');
    expect(drawerText('agent-node-running')).toBeUndefined();
    cleanup.splice(0).forEach((dispose) => dispose());
    document.body.innerHTML = '';

    access.denied = ['job-center:execution:list'];
    api.nodes.mockResolvedValue({ items: [agentNode({})], total: 1 });
    await mountPage();
    await openDetail();
    expect(drawerText('agent-node-running')).toBeUndefined();
    expect(api.running).not.toHaveBeenCalled();
  });

  it('marks old figures and says so when a node never reported', async () => {
    api.resources.mockResolvedValue({ ...resources, stale: true });
    await mountPage();
    await openDetail();
    expect(drawerText('agent-node-stale')).toContain('node-resources.stale');
    cleanup.splice(0).forEach((dispose) => dispose());
    document.body.innerHTML = '';

    api.resources.mockResolvedValue({
      collectedAt: '',
      disks: [],
      disksAt: '',
      points: [],
      range: '24h',
      stale: false,
    });
    await mountPage();
    await openDetail();
    expect(drawerText('agent-node-no-report')).toContain('node-resources.noReport');
    expect(drawerText('node-disks')).toBeUndefined();
  });

  // 和 Server 节点详情同样的六张图；没有样本的时间段是空值，图上断开，不能画成 0。
  it('draws the same six trends as a Server node and keeps the gaps', async () => {
    await mountPage();
    await openDetail();

    expect([...charts.keys()]).toEqual([
      'CPU',
      'monitor-dashboard.memory',
      'monitor-dashboard.processCpu',
      'monitor-dashboard.processMemory',
      'server-center.nodes.detail.goroutines',
      'monitor-dashboard.disk',
    ]);
    expect(charts.get('CPU')?.map((point) => point.value)).toEqual([37.5, null]);
    // 进程内存按 MB 画。
    expect(charts.get('monitor-dashboard.processMemory')?.map((point) => point.value)).toEqual([
      256,
      null,
    ]);
  });

  it('pages and filters the running tasks on the server', async () => {
    const page = await api.running();
    api.running.mockClear();
    api.running.mockResolvedValue({ ...page, total: 23 });
    await mountPage();
    await openDetail();

    document.querySelector<HTMLElement>('.ant-drawer .ant-pagination-item-3')!.click();
    await flush();
    expect(api.running).toHaveBeenLastCalledWith(
      expect.objectContaining({ keyword: undefined, page: 3, pageSize: 10 }),
    );

    // 搜索从第一页看起；输入中的内容翻页时不算数。
    const input = document.querySelector<HTMLInputElement>(
      '[data-test="agent-node-running-keyword"] input, input[data-test="agent-node-running-keyword"]',
    )!;
    input.value = ' sync ';
    input.dispatchEvent(new Event('input'));
    input.form!.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();
    expect(api.running).toHaveBeenLastCalledWith(
      expect.objectContaining({ keyword: 'sync', page: 1 }),
    );
  });

  // 停在第 3 页时任务跑完了大半，第 3 页已经没有内容：退回到还有内容的最后一页，不显示空表。
  it('falls back to the last page that still has tasks', async () => {
    const page = await api.running();
    api.running.mockResolvedValue({ ...page, total: 23 });
    await mountPage();
    await openDetail();
    api.running.mockClear();
    api.running.mockResolvedValue({ ...page, total: 12 });

    document.querySelector<HTMLElement>('.ant-drawer .ant-pagination-item-3')!.click();
    await flush();

    expect(api.running.mock.calls.map(([params]) => params.page)).toEqual([3, 2]);
  });

  it('opens the diagnostics of this node', async () => {
    await mountPage();
    await openDetail();

    document.querySelector<HTMLElement>('[data-test="agent-node-trends"]')!.click();

    expect(push).toHaveBeenCalledWith({
      path: '/agent-manager/diagnostics',
      query: { nodeId: 'node-1' },
    });
  });
});

describe('agent nodes page', () => {
  beforeEach(() => {
    api.resources.mockResolvedValue(resources);
    api.running.mockResolvedValue({ hidden: 0, items: [], total: 0 });
  });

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

    await openDetail();
    const rows = [...document.querySelectorAll('.ant-drawer .ant-table-tbody tr.ant-table-row')]
      .slice(-7)
      .map((row) => [...row.children].slice(0, 3).map((cell) => cell.textContent?.trim()));
    const connected = 'agent-manager.nodes.connected';
    const disconnected = 'agent-manager.nodes.disconnected';
    expect(rows).toEqual([
      ['control', connected, 'server-a'],
      ['task', connected, 'server-a'],
      ['task', connected, 'server-b'],
      ['report', connected, 'server-b'],
      ['log', connected, 'server-a'],
      ['config', disconnected, '—'],
      ['diagnostic', disconnected, '—'],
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
