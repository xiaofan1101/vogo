import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import NodesPage from '../index.vue';

const mocks = vi.hoisted(() => ({
  codes: ['server-center:node:list', 'server-center:node:sync-master-key'],
  nodes: vi.fn(),
  sync: vi.fn(),
}));
vi.mock('#/api/server-center', () => ({
  getServerNodesApi: mocks.nodes,
  syncServerMasterKeyApi: mocks.sync,
}));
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

function node(overrides: Record<string, unknown>) {
  return {
    builtAt: '',
    commit: 'abc',
    current: false,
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
  mocks.nodes.mockResolvedValue(nodeList());
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('server nodes page', () => {
  it('marks only the online nodes that lack the current master key', async () => {
    await mountPage();

    expect(query(`[data-test="server-node-key-1-${CURRENT}"]`)!.classList).toContain(
      'ant-tag-green',
    );
    expect(query(`[data-test="server-node-key-2-${CURRENT}"]`)!.classList).toContain('ant-tag-red');
    expect(query('[data-test="server-master-key-missing"]')!.textContent).toContain('server-b #2');
    // 已离线的进程不算：不标红，也不算在缺的节点里。
    expect(query(`[data-test="server-node-key-3-${CURRENT}"]`)!.classList).not.toContain(
      'ant-tag-red',
    );
    expect(query('[data-test="server-master-key-missing"]')!.textContent).not.toContain(
      'stopped-node',
    );
  });

  // 主密钥内容不经过浏览器：页面只提交指纹和当前账号的密码，由持有它的 Server 节点加密后发给缺的节点。
  it('syncs a key to the missing nodes after the password check and shows each result', async () => {
    mocks.sync.mockResolvedValue({
      results: [{ message: 'done', name: 'server-b', nodeId: 2, status: 'synced' }],
    });
    await mountPage();

    query(`[data-test="server-master-key-sync-${CURRENT}"]`)!.click();
    await flush();
    await typeInto(
      openModal().querySelector<HTMLInputElement>(
        '[data-test="encryption-verify-password"] input, input[data-test="encryption-verify-password"]',
      )!,
      'secret',
    );
    openModal().querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();

    expect(mocks.sync).toHaveBeenCalledWith({ code: '', fingerprint: CURRENT, password: 'secret' });
    const results = query('[data-test="server-sync-results"]')!;
    expect(results.textContent).toContain('server-center.nodes.syncStatus.synced');
    expect(results.textContent).toContain('server-b');
    expect(mocks.nodes).toHaveBeenCalledTimes(2);
  });

  it('cannot sync a key that was not generated in the admin console', async () => {
    await mountPage();

    expect(query(`[data-test="server-master-key-sync-${STRAY}"]`)).toBeNull();
    expect(document.body.textContent).toContain('server-center.nodes.roles.unregistered');
  });

  it('offers no sync without the sync permission', async () => {
    mocks.codes = ['server-center:node:list'];
    await mountPage();

    expect(query(`[data-test="server-master-key-sync-${CURRENT}"]`)).toBeNull();
  });

  it('does not ask nodes for local key files when the master key is a KMS', async () => {
    mocks.nodes.mockResolvedValue(nodeList({ masterKeyMode: 'kms', masterKeys: [] }));
    await mountPage();

    expect(document.body.textContent).toContain('server-center.nodes.kmsMode');
    expect(query(`[data-test="server-node-key-2-${CURRENT}"]`)).toBeNull();
  });
});
