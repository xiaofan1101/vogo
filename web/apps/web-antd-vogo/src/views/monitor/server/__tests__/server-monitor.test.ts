import type { Slots } from 'vue';

import type { ServerApi } from '#/api/monitor/server';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import ServerMonitor from '../index.vue';

const api = vi.hoisted(() => ({ info: vi.fn(), trend: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/monitor/server', () => ({ getServerInfoApi: api.info }));
vi.mock('#/api/monitor/operations', () => ({ getHostTrendApi: api.trend }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.default?.()]);
    },
  },
}));

const KB = 1024;
const MB = 1024 * KB;
const GB = 1024 * MB;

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
  const app = createApp({ render: () => h(ServerMonitor) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}

function described(host: HTMLElement) {
  return Object.fromEntries(
    [...host.querySelectorAll('.ant-descriptions-item-label')].map((label) => [
      label.textContent?.trim(),
      label.nextElementSibling?.textContent?.trim(),
    ]),
  );
}

function serverInfo(): ServerApi.ServerInfo {
  return {
    cpu: { available: true, systemSeconds: 1, usagePercent: 12, userSeconds: 2 },
    database: {
      available: false,
      idle: 0,
      inUse: 0,
      maxOpen: 0,
      message: '',
      openConnections: 0,
      waitCount: 0,
      waitDurationMs: 0,
    },
    disk: { available: true, free: 60 * GB, message: '', total: 100 * GB, used: 40 * GB },
    memory: { alloc: 1536, numGC: 3, sys: 512, totalAlloc: 5 * MB },
    network: { available: true, message: '', receivedBytes: 3 * KB, sentBytes: 0 },
    os: { arch: 'arm64', hostname: 'node-1', os: 'linux' },
    redis: { available: true, latencyMs: 1, message: '' },
    runtime: {
      buildTime: '',
      commit: '',
      cpuNum: 8,
      goroutineNum: 10,
      goVersion: 'go1.25',
      uptime: 60,
      version: '',
    },
    slowRequests: { available: true, count: 0, items: [], message: '', thresholdMs: 500 },
  };
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('server monitor', () => {
  // 后端按字节返回内存、磁盘、流量和进程内存，页面换算成合适的单位显示。
  it('shows byte counts from the server in readable units', async () => {
    api.info.mockResolvedValue(serverInfo());
    api.trend.mockResolvedValue({
      items: [
        {
          at: '2026-12-01 10:00:00',
          available: true,
          cpuPercent: 10,
          databaseAvailable: true,
          diskPercent: 40,
          instanceId: 'node-1',
          memoryPercent: 30,
          processMemory: 2 * GB,
          redisAvailable: true,
        },
      ],
    });
    const host = await mountPage();

    expect(described(host)).toMatchObject({
      'monitor.server.currentAllocated': '1.50 KB',
      'monitor.server.diskAvailable': '60.00 GB',
      'monitor.server.diskTotal': '100.00 GB',
      'monitor.server.networkReceived': '3.00 KB',
      'monitor.server.networkSent': '0 B',
      'monitor.server.systemAllocated': '512 B',
      'monitor.server.totalAllocated': '5.00 MB',
    });
    const trendRow = host.querySelector('tr.ant-table-row')!;
    expect([...trendRow.querySelectorAll('td')].map((cell) => cell.textContent?.trim())).toContain(
      '2.00 GB',
    );
  });
});
