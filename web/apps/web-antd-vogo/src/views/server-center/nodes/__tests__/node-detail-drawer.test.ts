import type { ServerCenterApi } from '#/api/server-center';

import { createApp, h, nextTick, reactive } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import NodeDetailDrawer from '../components/node-detail-drawer.vue';

const mocks = vi.hoisted(() => ({
  charts: [] as { points: { at: string; value: null | number }[]; title: string }[],
  codes: [] as string[],
  metrics: vi.fn(),
  push: vi.fn(),
  running: vi.fn(),
}));
vi.mock('#/api/server-center', () => ({
  getServerNodeMetricsApi: mocks.metrics,
  getServerNodeRunningTasksApi: mocks.running,
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: () => ({}) }));
vi.mock('#/api/request', () => ({ requestClient: {} }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: mocks.push }) }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => mocks.codes.includes(code)),
  }),
}));
vi.mock('#/components/node-resources/trend-chart.vue', () => ({
  default: {
    props: ['format', 'points', 'range', 'title'],
    setup: (props: { points: { at: string; value: null | number }[]; title: string }) => () => {
      mocks.charts.push({ points: props.points, title: props.title });
      return h('i', { 'data-test': 'chart' }, props.title);
    },
  },
}));

const CURRENT = '1111111111111111';
const PREVIOUS = '4444444444444444';
const STRAY = '3333333333333333';

function node(overrides: Partial<ServerCenterApi.ServerNode> = {}): ServerCenterApi.ServerNode {
  return {
    builtAt: '',
    commit: 'abc',
    current: false,
    gateway: null,
    hostname: 'host-a',
    instanceId: 'process-a',
    ip: '10.0.0.1',
    lastRenewAt: '2026-12-12T08:00:00Z',
    masterKeys: [CURRENT],
    masterKeysReportedAt: '2026-12-12T08:00:00Z',
    name: 'server-a',
    nodeId: 1,
    online: true,
    podName: '',
    probe: null,
    startedAt: '2026-12-12T07:00:00Z',
    version: 'v1.0.0',
    ...overrides,
  };
}

const list = {
  items: [],
  masterKeyMode: 'local',
  masterKeys: [
    { fingerprint: CURRENT, generatedAt: '', role: 'current' },
    { fingerprint: PREVIOUS, generatedAt: '', role: 'history' },
    { fingerprint: STRAY, generatedAt: '', role: 'unregistered' },
  ],
} as unknown as ServerCenterApi.NodeList;

function metrics(cpuPercent: number): ServerCenterApi.NodeMetrics {
  const point = { diskPercent: 1, goroutines: 9, memoryPercent: 1, processCpuPercent: 1 };
  return {
    items: [
      { ...point, at: '2026-12-12T07:00:00Z', cpuPercent, processMemory: 1024 },
      {
        at: '2026-12-12T07:30:00Z',
        cpuPercent: null,
        diskPercent: null,
        goroutines: null,
        memoryPercent: null,
        processCpuPercent: null,
        processMemory: null,
      },
    ],
    latest: {
      ...point,
      at: '2026-12-12T08:00:00Z',
      available: true,
      cpuPercent,
      databaseAvailable: true,
      diskTotal: 1,
      diskUsed: 1,
      memoryTotal: 1,
      memoryUsed: 1,
      message: '',
      processMemory: 1024,
      redisAvailable: false,
    },
    range: '24h',
    disks: [
      {
        device: '/dev/sda1',
        fsType: 'ext4',
        mountPoint: '/',
        total: 100 * 1024 ** 3,
        used: 40 * 1024 ** 3,
        usedPercent: 42.1,
      },
    ],
    disksAt: '2026-12-12T08:00:00Z',
    stale: false,
  };
}

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function openDrawer(value: ServerCenterApi.ServerNode) {
  const state = reactive({ node: value, open: false });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () =>
      h(NodeDetailDrawer, {
        list,
        node: state.node,
        'onUpdate:open': (next: boolean) => {
          state.open = next;
        },
        open: state.open,
      }),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  state.open = true;
  await flush();
  return state;
}

function text(name: string) {
  return document.querySelector(`[data-test="server-node-detail${name}"]`)?.textContent ?? '';
}

beforeEach(() => {
  mocks.charts = [];
  mocks.codes = ['server-center:node:list'];
  mocks.metrics.mockResolvedValue(metrics(12));
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('server node detail', () => {
  it('asks for the samples of exactly this process and keeps gaps in the trend', async () => {
    await openDrawer(node());

    expect(mocks.metrics).toHaveBeenCalledWith({
      instanceId: 'process-a',
      nodeId: 1,
      range: '24h',
    });
    expect(text('-latest')).toContain('12.0%');
    expect(text('-latest')).toContain('operations.common.unavailable');
    expect(mocks.charts.find((chart) => chart.title === 'CPU')?.points).toEqual([
      { at: '2026-12-12T07:00:00Z', value: 12 },
      { at: '2026-12-12T07:30:00Z', value: null },
    ]);
  });

  it('ignores a slow answer for the node that was open before', async () => {
    let answerFirst: (value: ServerCenterApi.NodeMetrics) => void = () => {};
    mocks.metrics.mockReturnValueOnce(
      new Promise((resolve) => {
        answerFirst = resolve;
      }),
    );
    const state = await openDrawer(node());

    state.node = node({ instanceId: 'process-b', nodeId: 2 });
    await flush();
    answerFirst(metrics(99));
    await flush();

    expect(text('-latest')).toContain('12.0%');
    expect(text('-latest')).not.toContain('99.0%');
  });

  it('lists the keys this node holds and lacks, without other nodes’ unregistered keys', async () => {
    await openDrawer(node());

    const keys = text('-keys');
    expect(keys).toContain('server-center.nodes.syncStatus.already');
    expect(keys).toContain('server-center.nodes.detail.keyMissing');
    expect(keys).not.toContain(STRAY);
  });

  it('shows why the last master key probe failed', async () => {
    await openDrawer(
      node({
        probe: {
          probeCheck: 'unwrap',
          probedAt: '2026-12-12T08:00:00Z',
          probeReason: 'key_file_missing',
          probeStatus: 'fail',
        },
      }),
    );

    expect(text('-probe')).toContain('server-center.encryption.probe.reasons.key_file_missing');
  });

  it('says so when the node has no samples yet', async () => {
    mocks.metrics.mockResolvedValue({
      disks: [],
      disksAt: '',
      items: [],
      latest: null,
      range: '24h',
      stale: false,
    });

    await openDrawer(node());

    expect(text('-no-samples')).toContain('server-center.nodes.detail.noSamples');
  });

  it('lists the disks and marks old samples', async () => {
    mocks.metrics.mockResolvedValue({ ...metrics(12), stale: true });

    await openDrawer(node());

    const disks = document.querySelector('[data-test="node-disks"]')?.textContent;
    expect(disks).toContain('/dev/sda1');
    expect(disks).toContain('40.00 GB');
    expect(disks).toContain('42.1%');
    expect(text('-stale')).toContain('node-resources.stale');
  });

  it('lists running scheduled tasks only for accounts that may see task logs', async () => {
    mocks.running.mockResolvedValue({
      items: [
        {
          durationMs: 61_000,
          id: '1',
          startedAt: '2026-12-12T07:59:00Z',
          taskName: 'Clean logs',
          triggerKind: 'manual',
        },
      ],
    });
    await openDrawer(node());
    expect(document.querySelector('[data-test="server-node-running"]')).toBeNull();
    expect(mocks.running).not.toHaveBeenCalled();
    cleanup.splice(0).forEach((dispose) => dispose());
    document.body.innerHTML = '';

    mocks.codes.push('system:cron:log-list');
    await openDrawer(node());

    expect(mocks.running).toHaveBeenCalledExactlyOnceWith({ instanceId: 'process-a', nodeId: 1 });
    const running = document.querySelector('[data-test="server-node-running"]')?.textContent;
    expect(running).toContain('Clean logs');
    expect(running).toContain('node-resources.triggerKinds.manual');
    expect(running).toContain('1.0 min');
  });

  it('links to profiling only for accounts that may open it', async () => {
    await openDrawer(node());
    expect(document.querySelector('[data-test="server-node-detail-profiling"]')).toBeNull();
    cleanup.splice(0).forEach((dispose) => dispose());
    document.body.innerHTML = '';

    mocks.codes.push('server-center:profiling:list');
    await openDrawer(node());
    document.querySelector<HTMLElement>('[data-test="server-node-detail-profiling"]')!.click();

    expect(mocks.push).toHaveBeenCalledWith({ name: 'ServerProfiling' });
  });
});
