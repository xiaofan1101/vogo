import type { Slots } from 'vue';

import type { AgentManagerApi } from '#/api/agent-manager';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import enMessages from '../../../../locales/langs/en-US/agent-manager.json';
import zhMessages from '../../../../locales/langs/zh-CN/agent-manager.json';
import DiagnosticsPage from '../index.vue';

const api = vi.hoisted(() => ({
  analysis: vi.fn(),
  environments: vi.fn(),
  nodes: vi.fn(),
  samples: vi.fn(),
}));
const i18n = vi.hoisted(() => {
  const state = { messages: undefined as Record<string, unknown> | undefined };
  // 设了语言包时按真实文案插值，否则返回键名和参数，便于断言页面传了什么。
  function translate(key: string, params?: Record<string, unknown>) {
    let message: unknown = state.messages;
    for (const part of key.replace(/^agent-manager\./, '').split('.')) {
      message = (message as Record<string, unknown> | undefined)?.[part];
    }
    if (typeof message === 'string') {
      return message.replaceAll(/\{(\w+)\}/g, (placeholder, name: string) =>
        params && name in params ? String(params[name]) : placeholder,
      );
    }
    return params ? `${key}:${JSON.stringify(params)}` : key;
  }
  return { state, translate };
});
const route = vi.hoisted(() => ({
  fullPath: '/agent-manager/diagnostics',
  path: '/agent-manager/diagnostics',
  query: {} as Record<string, string>,
}));
vi.mock('vue-router', () => ({ useRoute: () => route }));
vi.mock('#/api/request', () => ({ requestClient: {} }));
vi.mock('#/api/agent-manager', async (importOriginal) => ({
  ...(await importOriginal<typeof import('#/api/agent-manager')>()),
  getAgentDiagnosticAnalysisApi: api.analysis,
  getAgentDiagnosticsApi: api.samples,
  getAllAgentNodesApi: api.nodes,
  getRuntimeEnvironmentOptionsApi: api.environments,
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.includes('agent-manager:diagnostic:list'),
  }),
}));
vi.mock('@vben/icons', () => ({
  IconifyIcon: (props: { icon?: string }) => h('span', { 'data-icon': props.icon }),
}));
vi.mock('#/locales', () => ({ $t: i18n.translate }));
vi.mock('#/components/profiling/profiling-panel.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.search?.(), slots.default?.()]);
    },
  },
}));

function sample(
  overrides: Partial<AgentManagerApi.DiagnosticSample> = {},
): AgentManagerApi.DiagnosticSample {
  return {
    agentId: 'agent-1',
    agentName: 'Agent 1',
    agentType: 'task',
    collectedAt: '2026-08-29T01:00:00Z',
    cpuPercent: 10,
    deadLetterItems: 0,
    diskFreeBytes: '1024',
    environmentId: 'env-1',
    environmentName: 'Production',
    gcPauseNs: '0',
    goroutines: 10,
    handlerMetrics: {},
    heapBytes: '256',
    id: 'sample-1',
    memoryBytes: '512',
    nodeId: 'node-1',
    openFds: 5,
    outboxItems: 0,
    queueDepth: 0,
    reconnectCount: '0',
    runningTasks: 0,
    spoolBytes: '0',
    unavailableMetrics: [],
    websocketRttMs: '10',
    ...overrides,
  };
}

function node(index: number) {
  return {
    agentId: `agent-${index}`,
    environmentId: 'env-1',
    environmentName: 'Production',
    id: `node-${index}`,
    name: `Agent ${index}`,
  } as AgentManagerApi.AgentNode;
}

const fullSample = sample({
  agentName: 'Agent 1 (renamed)',
  collectedAt: '2026-08-29T01:02:00Z',
  cpuPercent: 12.5,
  deadLetterItems: 1,
  diskFreeBytes: '1073741824',
  environmentName: 'Production EU',
  gcPauseNs: '1500000',
  goroutines: 42,
  handlerMetrics: { 'task.run': { count: 3 } },
  heapBytes: '268435456',
  id: 'sample-3',
  memoryBytes: '536870912',
  openFds: 17,
  outboxItems: 5,
  queueDepth: 4,
  reconnectCount: '2',
  runningTasks: 3,
  websocketRttMs: '35',
});
const partialSample = sample({
  collectedAt: '2026-08-29T01:01:00Z',
  cpuPercent: null,
  diskFreeBytes: null,
  id: 'sample-2',
  unavailableMetrics: ['cpuPercent', 'diskFreeBytes'],
});

function analysis(
  recent: AgentManagerApi.DiagnosticSample[],
  sampleCount: number,
): AgentManagerApi.DiagnosticAnalysis {
  const point = {
    hostCpuPercent: 80,
    hostMemoryPercent: 25,
    memoryBytes: '512',
    queueDepth: 0,
    websocketRttMs: '10',
  };
  return {
    bucketSeconds: 60,
    firstReconnectCount: '0',
    from: '2026-08-29T01:00:00Z',
    points: [
      { ...point, at: '2026-08-29T01:00:00Z', cpuPercent: 10 },
      { ...point, at: '2026-08-29T01:01:00Z', cpuPercent: null },
      { ...point, at: '2026-08-29T01:02:00Z', cpuPercent: 12.5 },
    ],
    recent,
    sampleCount,
    to: '2026-08-29T01:03:00Z',
  };
}

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(DiagnosticsPage);
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

async function openSelect(select: Element) {
  select
    .querySelector('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
}

function option(label: string) {
  return [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')].find(
    (item) => item.textContent?.trim() === label,
  )!;
}

async function clickButton(text: string) {
  [...document.querySelectorAll<HTMLButtonElement>('button')]
    .find((button) => button.textContent?.trim() === text)!
    .click();
  await flush();
}

async function analyseNode(label: string) {
  const nodeFilter = [...document.querySelectorAll('.ant-form-item')].find(
    (item) =>
      item.querySelector('.ant-form-item-label')?.textContent?.trim() ===
      i18n.translate('agent-manager.diagnostics.node'),
  )!;
  await openSelect(nodeFilter);
  option(label).click();
  await flush();
  await clickButton(i18n.translate('common.search'));
}

function tableRows(table: Element) {
  const headers = [...table.querySelectorAll('.ant-table-thead th')].map(
    (cell) => cell.textContent?.trim() ?? '',
  );
  return [...table.querySelectorAll('.ant-table-tbody tr.ant-table-row')].map((row) =>
    Object.fromEntries(
      headers.map((title, index) => [
        title.replace('agent-manager.diagnostics.', ''),
        row.children[index]?.textContent?.trim(),
      ]),
    ),
  );
}

async function hoverText(target: Element) {
  const before = new Set(document.querySelectorAll('.ant-tooltip-inner'));
  target.dispatchEvent(new MouseEvent('mouseenter'));
  await new Promise((resolve) => setTimeout(resolve, 150));
  await flush();
  const tooltip = [...document.querySelectorAll('.ant-tooltip-inner')].find(
    (item) => !before.has(item),
  );
  target.dispatchEvent(new MouseEvent('mouseleave'));
  return tooltip?.textContent?.trim() ?? '';
}

beforeEach(() => {
  api.environments.mockResolvedValue({
    items: [{ code: 'production', id: 'env-1', isDefault: true, name: 'Production' }],
  });
  api.nodes.mockResolvedValue([1, 2, 3, 4, 5, 6].map((index) => node(index)));
  api.samples.mockResolvedValue({ items: [fullSample, partialSample], total: 2 });
  api.analysis.mockResolvedValue(analysis([fullSample, partialSample, sample()], 3));
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  i18n.state.messages = undefined;
  vi.clearAllMocks();
});

describe('agent diagnostics page', () => {
  it('analyses the selected node with its latest sample, trend line and every reported metric', async () => {
    await mountPage();
    expect(document.querySelector('[data-test="agent-diagnostics-select-node"]')).not.toBeNull();
    expect(api.analysis).not.toHaveBeenCalled();

    await analyseNode('Agent 1 (agent-1)');

    expect(api.analysis).toHaveBeenCalledWith({
      collectedFrom: undefined,
      collectedTo: undefined,
      nodeId: 'node-1',
    });
    expect(api.samples).toHaveBeenLastCalledWith(
      expect.objectContaining({ nodeId: 'node-1', page: 1, pageSize: 20 }),
    );
    expect(document.querySelector('.ant-tabs-tabpane-active .ant-card')?.textContent).toContain(
      'Production EU · Agent 1 (renamed)',
    );
    // 没有 CPU 值的时间段不进趋势线，其余两点按时间排成从左到右的折线；下面标出实际分析的时间范围。
    const trend = document.querySelector('polyline.text-primary')!.getAttribute('points')!;
    expect(trend.split(' ').map((point) => point.split(',')[0])).toEqual(['0.00', '100.00']);
    const windowLabels = document.querySelector('[data-test="agent-diagnostics-window"]')!.children;
    expect([...windowLabels].map((item) => item.textContent)).toEqual(
      ['2026-08-29T01:00:00Z', '2026-08-29T01:03:00Z'].map((time) =>
        dayjs(time).format('YYYY-MM-DD HH:mm:ss'),
      ),
    );
    const tables = document.querySelectorAll('.ant-tabs-tabpane-active .ant-table');
    const [full, partial] = tableRows(tables[tables.length - 1]!);
    expect(full).toMatchObject({
      // 采集时间按本地时区显示，不显示后端返回的 UTC 原始值。
      collectedAt: dayjs('2026-08-29T01:02:00Z').format('YYYY-MM-DD HH:mm:ss'),
      cpu: '12.5%',
      deadLetters: '1',
      diskFree: '1.0 GiB',
      gcPause: '1.50 ms',
      goroutines: '42',
      handlerMetrics: 'agent-manager.diagnostics.viewDetails',
      heap: '256.0 MiB',
      memory: '512.0 MiB',
      openFds: '17',
      outbox: '5',
      queue: '4',
      reconnects: '2',
      rtt: '35 ms',
      running: '3',
      unavailableMetrics: '-',
    });
    expect(partial).toMatchObject({ cpu: '-', diskFree: '-' });
    expect(partial?.unavailableMetrics).toContain('cpuPercent');
    expect(partial?.unavailableMetrics).toContain('diskFreeBytes');
    await clickButton('agent-manager.diagnostics.viewDetails');
    expect(document.querySelector('.ant-popover pre')?.textContent).toContain('"task.run"');
  });

  // 从节点详情点「查看趋势」进来：直接看那个节点，不用再选一次。
  it('analyses the node it was opened for', async () => {
    route.query = { nodeId: 'node-1' };
    try {
      await mountPage();
    } finally {
      route.query = {};
    }

    expect(api.analysis).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ nodeId: 'node-1' }),
    );
    expect(api.samples).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ nodeId: 'node-1' }),
    );
  });

  it('compares at most five nodes, each summarised by the backend', async () => {
    api.analysis.mockImplementation(async ({ nodeId }: { nodeId: string }) =>
      analysis([sample({ agentId: nodeId.replace('node', 'agent'), nodeId })], 2880),
    );
    await mountPage();

    await openSelect(document.querySelector('.ant-select-multiple')!);
    for (const index of [1, 2, 3, 4, 5]) {
      option(`Agent ${index} (agent-${index})`).click();
      await flush();
    }

    expect(option('Agent 6 (agent-6)').classList).toContain('ant-select-item-option-disabled');
    await clickButton('agent-manager.diagnostics.compare');
    expect(api.analysis.mock.calls.map(([query]) => query.nodeId)).toEqual([
      'node-1',
      'node-2',
      'node-3',
      'node-4',
      'node-5',
    ]);
    const comparison = tableRows(
      document.querySelectorAll('.ant-tabs-tabpane-active .ant-table')[0]!,
    );
    expect(comparison.map((row) => [row.node, row['listColumns.nodeId']])).toEqual([
      ['Agent 1', 'node-1'],
      ['Agent 2', 'node-2'],
      ['Agent 3', 'node-3'],
      ['Agent 4', 'node-4'],
      ['Agent 5', 'node-5'],
    ]);
    expect(comparison[0]).toMatchObject({
      'listColumns.sampleCount': '2880',
      thresholdStatus: 'agent-manager.diagnostics.thresholdStatuses.healthy',
    });
  });

  it.each([
    ['zh-CN', zhMessages],
    ['en-US', enMessages],
  ])(
    'states the analysis window, five-node limit and default thresholds in %s',
    async (_, messages) => {
      i18n.state.messages = messages;
      await mountPage();
      await analyseNode('Agent 1 (agent-1)');
      const [trendHint, thresholdHint, comparisonHint] = [
        ...document.querySelectorAll('.ant-tabs-tabpane-active [data-icon="lucide:circle-help"]'),
      ];

      const windowText = await hoverText(trendHint!);
      expect(windowText).toBe(messages.diagnostics.analysisWindowHint);
      expect(await hoverText(thresholdHint!)).toBe(messages.diagnostics.productDefaultThresholds);
      const comparisonText = await hoverText(comparisonHint!);
      expect(comparisonText).toContain('5');
      expect(comparisonText).not.toMatch(/[{}]/);
    },
  );
});
