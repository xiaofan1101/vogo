import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import NodesPage from '../index.vue';

const mocks = vi.hoisted(() => ({
  codes: ['server-center:node:list', 'server-center:node:sync-master-key'],
  metrics: vi.fn(),
  nodes: vi.fn(),
  sync: vi.fn(),
}));
vi.mock('#/api/server-center', () => ({
  getServerNodeMetricsApi: mocks.metrics,
  getServerNodesApi: mocks.nodes,
  syncServerMasterKeysApi: mocks.sync,
}));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('../components/node-trend-chart.vue', () => ({ default: { render: () => null } }));
vi.mock('#/api/request', () => ({ requestClient: {} }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => mocks.codes.includes(code)),
  }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.actions?.(), slots.default?.()]);
    },
  },
}));

const CURRENT = '1111111111111111';
const UNUSED = '2222222222222222';
const STRAY = '3333333333333333';
const PREVIOUS = '4444444444444444';

function node(overrides: Record<string, unknown>) {
  return {
    builtAt: '',
    commit: 'abc',
    current: false,
    gateway: null,
    hostname: 'host',
    instanceId: 'pod-a',
    ip: '10.0.0.1',
    lastRenewAt: '2026-12-12T08:00:00Z',
    masterKeys: [CURRENT],
    masterKeysReportedAt: '2026-12-12T08:00:00Z',
    name: 'server-a',
    nodeId: 1,
    online: true,
    podName: 'server-a',
    probe: null,
    startedAt: '2026-12-12T07:00:00Z',
    version: 'v1.0.0',
    ...overrides,
  };
}

function nodeList(overrides: Record<string, unknown> = {}) {
  return {
    items: [
      node({ current: true }),
      node({ instanceId: 'pod-b', masterKeys: [], name: 'server-b', nodeId: 2 }),
      node({ instanceId: 'pod-c', masterKeys: [], name: 'stopped-node', nodeId: 3, online: false }),
    ],
    masterKeyMode: 'local',
    masterKeys: [
      { fingerprint: CURRENT, generatedAt: '', role: 'current' },
      { fingerprint: UNUSED, generatedAt: '2026-12-12T06:00:00Z', role: 'unused' },
      { fingerprint: STRAY, generatedAt: '', role: 'unregistered' },
    ],
    ...overrides,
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
  const app = createApp({ render: () => h(NodesPage) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function keysCell(nodeId: number) {
  return query(`[data-test="server-node-keys-${nodeId}"]`)!;
}

function syncButton(nodeId: number) {
  return query(`[data-test="server-node-sync-${nodeId}"]`) as HTMLButtonElement | null;
}

function detailButton(nodeId: number) {
  return query(`[data-test="server-node-detail-${nodeId}"]`)!;
}

async function syncWithPassword(button: HTMLElement, password: string) {
  button.click();
  await flush();
  await typeInto(
    openModal().querySelector<HTMLInputElement>(
      'input[data-test="encryption-verify-password"], [data-test="encryption-verify-password"] input',
    )!,
    password,
  );
  openModal().querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
}

function query(selector: string) {
  return document.querySelector<HTMLElement>(selector);
}

function openModal() {
  return [...document.querySelectorAll<HTMLElement>('.ant-modal-wrap')].find(
    (wrap) => wrap.style.display !== 'none',
  )!;
}

async function typeInto(input: HTMLInputElement, value: string) {
  input.value = value;
  input.dispatchEvent(new Event('input'));
  await flush();
}

beforeEach(() => {
  mocks.codes = ['server-center:node:list', 'server-center:node:sync-master-key'];
  mocks.metrics.mockResolvedValue({ items: [], latest: null, range: '24h' });
  mocks.nodes.mockResolvedValue(nodeList());
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('server nodes page', () => {
  it('shows per node which local master keys it lacks, judged only on online nodes', async () => {
    await mountPage();

    expect(keysCell(1).textContent?.trim()).toBe(
      'server-center.nodes.keyStates.missingUnused:{"count":1}',
    );
    expect(keysCell(2).textContent?.trim()).toBe('server-center.nodes.keyStates.missingCurrent');
    expect(keysCell(3).textContent?.trim()).toBe('server-center.nodes.keyStates.offline');
    // 节点上有但没登记的主密钥不能同步，别的节点缺它不算缺。
    expect(document.body.textContent).not.toContain(STRAY);
  });

  it('shows per node whether its Agent gateway runs and why it does not', async () => {
    const gateway = (overrides: Record<string, unknown>) => ({
      address: ':9443',
      agents: 0,
      reason: '',
      running: false,
      ...overrides,
    });
    mocks.nodes.mockResolvedValue(
      nodeList({
        items: [
          node({ gateway: gateway({ agents: 3, running: true }) }),
          node({ gateway: gateway({ reason: 'gateway_disabled' }), nodeId: 2 }),
          node({ gateway: gateway({ reason: 'gateway_start_failed' }), nodeId: 3 }),
          node({ nodeId: 4 }),
          node({ nodeId: 5, online: false }),
        ],
      }),
    );

    await mountPage();

    const cell = (nodeId: number) => query(`[data-test="server-node-gateway-${nodeId}"]`)!;
    expect([1, 2, 3, 4, 5].map((nodeId) => cell(nodeId).textContent?.trim())).toEqual([
      'server-center.nodes.gatewayStates.running:{"count":3}',
      'server-center.nodes.gatewayStates.disabled',
      'server-center.nodes.gatewayStates.stopped',
      'server-center.nodes.gatewayStates.notReported',
      '—',
    ]);
    cell(3).querySelector('.ant-tag')!.dispatchEvent(new MouseEvent('mouseenter'));
    await new Promise((resolve) => setTimeout(resolve, 200));
    await flush();
    expect(query('.ant-tooltip')?.textContent).toBe(
      'agent-manager.gatewayCertificate.reasons.gateway_start_failed',
    );
  });

  it('counts the previous keys a node lacks and says when it holds every key', async () => {
    mocks.nodes.mockResolvedValue(
      nodeList({
        items: [
          node({ masterKeys: [CURRENT, PREVIOUS, UNUSED] }),
          node({ instanceId: 'pod-b', masterKeys: [CURRENT, UNUSED], name: 'server-b', nodeId: 2 }),
        ],
        masterKeys: [
          { fingerprint: CURRENT, generatedAt: '', role: 'current' },
          { fingerprint: PREVIOUS, generatedAt: '', role: 'history' },
          { fingerprint: UNUSED, generatedAt: '', role: 'unused' },
        ],
      }),
    );

    await mountPage();

    expect(keysCell(1).textContent?.trim()).toBe('server-center.nodes.keyStates.complete');
    expect(keysCell(2).textContent?.trim()).toBe(
      'server-center.nodes.keyStates.missingHistory:{"count":1}',
    );
    expect(syncButton(1)!.disabled).toBe(true);
    expect(syncButton(2)!.disabled).toBe(false);
  });

  it('syncs every key one node lacks after the password check and shows each result', async () => {
    mocks.sync.mockResolvedValue({
      results: [
        { fingerprint: CURRENT, message: 'ok', name: 'server-b #2', nodeId: 2, status: 'synced' },
        {
          fingerprint: UNUSED,
          message: 'late',
          name: 'server-b #2',
          nodeId: 2,
          status: 'unconfirmed',
        },
      ],
    });
    await mountPage();

    await syncWithPassword(syncButton(2)!, 'current-secret');

    expect(mocks.sync).toHaveBeenCalledWith({
      all: false,
      code: '',
      nodeId: 2,
      password: 'current-secret',
    });
    const results = query('[data-test="server-sync-results"]')!.textContent;
    expect(results).toContain('server-center.nodes.syncStatus.synced');
    expect(results).toContain(UNUSED);
    expect(mocks.nodes).toHaveBeenCalledTimes(2);
  });

  it('syncs every online node that lacks a key in one go', async () => {
    mocks.sync.mockResolvedValue({ results: [] });
    await mountPage();

    await syncWithPassword(query('[data-test="server-nodes-sync-all"]')!, 'current-secret');

    expect(mocks.sync).toHaveBeenCalledWith({
      all: true,
      code: '',
      nodeId: 0,
      password: 'current-secret',
    });
    expect(query('[data-test="server-sync-nothing"]')).not.toBeNull();
  });

  it('cannot sync to an offline node', async () => {
    await mountPage();

    expect(syncButton(3)!.disabled).toBe(true);
  });

  it('offers no sync without the sync permission', async () => {
    mocks.codes = ['server-center:node:list'];
    await mountPage();

    expect(syncButton(2)).toBeNull();
    expect(query('[data-test="server-nodes-sync-all"]')).toBeNull();
    expect(detailButton(2)).not.toBeNull();
  });

  it('opens a node and refreshes both its details and the list', async () => {
    await mountPage();

    detailButton(2).click();
    await flush();
    mocks.nodes.mockResolvedValue(
      nodeList({ items: [node({ instanceId: 'pod-b', nodeId: 2, version: 'v2.0.0' })] }),
    );
    query('[data-test="server-node-detail-refresh"]')!.click();
    await flush();

    expect(mocks.metrics).toHaveBeenCalledTimes(2);
    expect(mocks.metrics.mock.calls[1]![0]).toMatchObject({ instanceId: 'pod-b', nodeId: 2 });
    expect(query('[data-test="server-node-detail"]')?.textContent).toContain('v2.0.0');
  });

  it('does not ask nodes for local key files when the master key is a KMS', async () => {
    mocks.nodes.mockResolvedValue(
      nodeList({
        masterKeyMode: 'kms',
        masterKeys: [{ fingerprint: STRAY, generatedAt: '', role: 'unregistered' }],
      }),
    );

    await mountPage();

    expect(keysCell(2).textContent?.trim()).toBe('server-center.nodes.keyStates.notNeeded');
    expect(syncButton(2)!.disabled).toBe(true);
    expect((query('[data-test="server-nodes-sync-all"]') as HTMLButtonElement).disabled).toBe(true);
  });
});
