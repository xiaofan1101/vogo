import type { Slots } from 'vue';

import type { MonitorOperationsApi } from '../../../../api/monitor/operations';

import { createApp, effectScope, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import labels from '../../../../locales/langs/zh-CN/monitor-dashboard.json';
import operations from '../../../../locales/langs/zh-CN/operations.json';
import {
  buildTrendPoints,
  formatMetric,
  hostSampleState,
  listedHostSamples,
  recentIncidents,
  sortModules,
  trendStatistics,
} from '../data';
import Overview from '../index.vue';
import { useMonitorDashboard } from '../use-dashboard';

const api = vi.hoisted(() => ({
  overview: vi.fn(),
  trend: vi.fn(),
  modules: vi.fn(),
  alerts: vi.fn(),
  detail: vi.fn(),
  ack: vi.fn(),
  push: vi.fn(),
  permissions: new Set<string>(),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => api.permissions.has(code)),
  }),
}));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: api.push }) }));
vi.mock('@vben/preferences', async () => {
  const { ref } = await import('vue');
  return {
    preferences: { theme: { colorPrimary: '#3168ee' } },
    usePreferences: () => ({ locale: ref('zh-CN'), isDark: ref(false) }),
  };
});
vi.mock('@vben/icons', () => ({ IconifyIcon: { template: '<i />' } }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.default?.()]);
    },
  },
}));
vi.mock('../trend-chart.vue', () => ({
  default: { template: '<div data-testid="trend-chart" />' },
}));
vi.mock('#/api/monitor/operations', () => ({
  getMonitorOverviewApi: api.overview,
  getRequestTrendApi: api.trend,
  getRequestModulesApi: api.modules,
  getAlertIncidentListApi: api.alerts,
  getAlertIncidentDetailApi: api.detail,
  acknowledgeAlertIncidentApi: api.ack,
}));
vi.mock('#/locales', () => ({
  $t: (key: string, values: Record<string, unknown> = {}) => {
    const [namespace, ...parts] = key.split('.');
    let value: any = namespace === 'monitor-dashboard' ? labels : operations;
    for (const part of parts) value = value?.[part];
    return typeof value === 'string'
      ? value.replaceAll(/\{(\w+)\}/g, (_, name) => String(values[name]))
      : key;
  },
}));

const start = Date.parse('2026-09-17T00:00:00Z');
const point = (at: number, count = 10, average = 50): MonitorOperationsApi.RequestTrendItem => ({
  at: new Date(at).toISOString(),
  requestCount: count,
  errorCount: 1,
  errorRate: 10,
  averageMs: average,
  p95Ms: 100,
});
const hostSample = (id: string, at = Date.now()): MonitorOperationsApi.HostTrendItem => ({
  at: new Date(at).toISOString(),
  instanceId: id,
  available: true,
  cpuPercent: 24,
  memoryPercent: 35,
  diskPercent: 12,
  processCpuPercent: 10,
  processMemory: 1024 ** 2,
  databaseAvailable: true,
  redisAvailable: true,
  message: '',
});
const moduleRow = (name: string, count: number, p95 = 100): MonitorOperationsApi.ModuleItem => ({
  module: name,
  requestCount: count,
  errorCount: 0,
  errorRate: 0,
  averageMs: 20,
  p95Ms: p95,
});
const incident = (
  id: string,
  status = 'firing',
  at = start,
): MonitorOperationsApi.AlertIncidentItem =>
  ({
    id,
    status,
    ruleName: `Rule ${id}`,
    metric: 'request.p95_ms',
    currentValue: 520,
    thresholdValue: 400,
    occurrenceCount: 1,
    lastSeenAt: new Date(at).toISOString(),
    createdAt: new Date(at).toISOString(),
  }) as MonitorOperationsApi.AlertIncidentItem;
const overviewData = (
  count = 42,
  range = '24h',
  hosts: MonitorOperationsApi.HostTrendItem[] = [hostSample('vogo-1')],
) => ({
  range,
  since: new Date(start).toISOString(),
  until: new Date(start + 24 * 3_600_000).toISOString(),
  summary: {
    requestCount: count,
    errorRate: 0,
    p95Ms: 250,
    slowCount: 0,
    activeMemberCount: 0,
    onlineAdminCount: 2,
    pendingTaskCount: 0,
    firingAlertCount: 1,
    telemetryDropped: 0,
  },
  hosts,
});
const cleanup: (() => void)[] = [];
async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
async function mount() {
  const element = document.createElement('div');
  document.body.append(element);
  const app = createApp({ render: () => h(Overview) });
  app.use(Antd);
  app.mount(element);
  cleanup.push(() => {
    app.unmount();
    element.remove();
  });
  await flush();
  return element;
}
function dashboard() {
  const scope = effectScope();
  const result = scope.run(useMonitorDashboard);
  cleanup.push(() => scope.stop());
  if (!result) throw new Error('Dashboard scope was not created');
  return result;
}
function button(root: ParentNode, text: string) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.replaceAll(/\s/g, '') === text.replaceAll(/\s/g, ''),
  );
}
beforeEach(() => {
  vi.clearAllMocks();
  api.permissions = new Set([
    'monitor:alert:acknowledge',
    'monitor:alert:list',
    'monitor:overview:view',
    'monitor:request:view',
    'monitor:server:view',
  ]);
  api.overview.mockResolvedValue(overviewData());
  api.trend.mockResolvedValue({ items: [point(start)] });
  api.modules.mockResolvedValue({
    items: ['auth', 'dept', 'member', 'menu', 'role', 'notice'].map((name, index) =>
      moduleRow(name, 20 - index),
    ),
  });
  api.alerts.mockImplementation(async ({ status }) => ({
    items: status === 'firing' ? [incident('alert-1')] : [],
    total: status === 'firing' ? 1 : 0,
  }));
  api.detail.mockResolvedValue({ item: incident('alert-1') });
  api.ack.mockResolvedValue({});
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
});

describe('monitoring data semantics', () => {
  it('weights average latency by requests and preserves unknown fields', () => {
    expect(trendStatistics([point(start, 10, 10), point(start + 3_600_000, 30, 30)])).toEqual({
      average: 25,
      errors: 2,
      peak: 30,
    });
    expect(trendStatistics([])).toEqual({});
    expect(trendStatistics([point(start, 0)]).average).toBeUndefined();
    expect(formatMetric(undefined)).toBe('—');
    expect(formatMetric(0)).toBe('0');
  });
  it('keeps missing buckets and idle latency as null instead of inventing zero latency', () => {
    const items = [point(start), point(start + 2 * 3_600_000, 0)];
    const result = buildTrendPoints(items, '24h');
    expect(result).toEqual([
      { at: start, requests: 10, p95: 100, errorRate: 10 },
      { at: start + 3_600_000, requests: null, p95: null, errorRate: null },
      { at: start + 2 * 3_600_000, requests: 0, p95: null, errorRate: null },
    ]);
    expect(buildTrendPoints([point(start)], '1h')).toHaveLength(1);
    expect(buildTrendPoints([], '24h')).toEqual([]);
  });
  it('aligns 7-day buckets to the backend six-hour interval, including empty edges', () => {
    const items = [point(start + 6 * 3_600_000)];
    const result = buildTrendPoints(items, '7d', {
      since: new Date(start + 1000).toISOString(),
      until: new Date(start + 18 * 3_600_000).toISOString(),
    });
    expect(result.map((item) => item.requests)).toEqual([null, 10, null]);
  });
  it('aligns gaps with the actual API bucket origin, including database timezone offsets', () => {
    // PostgreSQL date_bin uses the database timezone for its timestamptz origin.
    const bucketAt = start + 4 * 3_600_000;
    const result = buildTrendPoints([point(bucketAt)], '7d', {
      since: new Date(start).toISOString(),
      until: new Date(start + 12 * 3_600_000).toISOString(),
    });
    expect(result.find((item) => item.at === bucketAt)?.requests).toBe(10);
    expect(result.map((item) => item.requests)).toEqual([null, 10, null]);
  });
  it('drops host samples whose node or time is hidden by field permissions', () => {
    const items = listedHostSamples([
      hostSample('a', start),
      { ...hostSample('b', start), instanceId: undefined as unknown as string },
      { ...hostSample('c', start), at: undefined as unknown as string },
    ]);
    expect(items.map((item) => item.instanceId)).toEqual(['a']);
  });
  it('distinguishes stale, unavailable and unknown host samples', () => {
    expect(hostSampleState(hostSample('a', start), start + 6 * 60_000)).toBe('stale');
    expect(hostSampleState(undefined, start)).toBe('unknown');
    expect(hostSampleState({ ...hostSample('a', start), available: false }, start)).toBe(
      'unavailable',
    );
  });
  it('sorts the returned modules without mutating their API order', () => {
    const items = [moduleRow('a', 20, 100), moduleRow('b', 10, 500)];
    expect(sortModules(items, 'p95Ms').map((item) => item.module)).toEqual(['b', 'a']);
    expect(items[0]?.module).toBe('a');
  });
  it('prioritizes active incidents and deduplicates incidents that changed status during loading', () => {
    const result = recentIncidents([
      incident('resolved', 'resolved', start + 1000),
      incident('ack', 'acknowledged'),
      incident('live'),
      incident('live', 'acknowledged', start + 3000),
    ]);
    expect(result.map((item) => item.id)).toEqual(['live', 'ack', 'resolved']);
  });
});

describe('dashboard loading', () => {
  it('loads only APIs permitted for overview-only users', async () => {
    api.permissions = new Set(['monitor:overview:view']);
    const state = dashboard();
    await state.load('7d');
    expect(api.overview).toHaveBeenCalledWith('7d');
    expect(state.hosts.value.data?.map((item) => item.instanceId)).toEqual(['vogo-1']);
    expect(api.trend).not.toHaveBeenCalled();
    expect(api.modules).not.toHaveBeenCalled();
    expect(api.alerts).not.toHaveBeenCalled();
    expect(state.canAcknowledge.value).toBe(false);
    expect(state.canServer.value).toBe(false);
  });
  it('does not load any monitoring data without overview permission', async () => {
    api.permissions.clear();
    const state = dashboard();
    await state.load('24h');
    for (const fn of [api.overview, api.trend, api.modules, api.alerts])
      expect(fn).not.toHaveBeenCalled();
  });
  it('isolates a failed panel and clears its old data', async () => {
    const state = dashboard();
    await state.load('24h');
    api.trend.mockRejectedValue(new Error('unavailable'));
    await state.load('1h');
    expect(state.trend.value).toEqual({ loading: false, failed: true });
    expect(state.modules.value.data).toHaveLength(6);
    expect(state.overview.value.data?.summary.requestCount).toBe(42);
    expect(state.loading.value).toBe(false);
  });
  it('ignores late responses from a previously selected range', async () => {
    let finish!: (value: unknown) => void;
    api.overview
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            finish = resolve;
          }),
      )
      .mockResolvedValueOnce(overviewData(100, '1h'));
    const state = dashboard();
    const first = state.load('24h');
    await state.load('1h');
    finish(overviewData(42));
    await first;
    expect(state.overview.value.data?.summary.requestCount).toBe(100);
    expect(state.overview.value.data?.range).toBe('1h');
  });
});

describe('dashboard interactions', () => {
  it('expands the module list and opens actual module and host details', async () => {
    const root = await mount();
    expect(root.querySelectorAll('.monitor-table tbody tr')).toHaveLength(5);
    button(root, labels.expand)?.click();
    await flush();
    expect(root.querySelectorAll('.monitor-table tbody tr')).toHaveLength(6);
    root.querySelector<HTMLButtonElement>('.monitor-module-button')?.click();
    await flush();
    expect(root.querySelector('.monitor-detail')?.textContent).toContain('身份认证 · 模块详情');
    button(root, labels.requestAnalysis)?.click();
    expect(api.push).toHaveBeenCalledWith({ name: 'MonitorRequest' });
    button(root, labels.viewResources)?.click();
    await flush();
    expect(root.querySelector('.monitor-detail')?.textContent).toContain('vogo-1');
  });
  it('confirms an alert through the API and retains the authoritative active count', async () => {
    const root = await mount();
    button(root, 'Rule alert-1')?.click();
    await flush();
    api.detail.mockResolvedValue({ item: incident('alert-1', 'acknowledged') });
    api.alerts.mockImplementation(async ({ status }) => ({
      items: status === 'acknowledged' ? [incident('alert-1', 'acknowledged')] : [],
      total: 1,
    }));
    button(root, labels.acknowledge)?.click();
    await flush();
    expect(api.ack).toHaveBeenCalledExactlyOnceWith(['alert-1']);
    expect(root.querySelector('.monitor-alert-badge')?.textContent).toContain('1 项告警待关注');
    expect(button(root, labels.acknowledge)).toBeUndefined();
    expect(root.querySelector('.monitor-detail')?.textContent).toContain(labels.acknowledged);
  });
  it('does not expose acknowledgment without permission', async () => {
    api.permissions.delete('monitor:alert:acknowledge');
    const root = await mount();
    button(root, 'Rule alert-1')?.click();
    await flush();
    expect(button(root, labels.acknowledge)).toBeUndefined();
    expect(api.ack).not.toHaveBeenCalled();
  });
  it('shows unknown host health and unavailable metrics after request failures', async () => {
    api.overview.mockRejectedValue(new Error('offline'));
    const root = await mount();
    expect(root.textContent).toContain(labels.healthUnknown);
    expect(root.textContent).toContain(labels.overviewFailed);
    expect(root.querySelector('[data-metric="requests"] .monitor-value')?.textContent?.trim()).toBe(
      '—',
    );
    expect(root.querySelector('.monitor-table')).not.toBeNull();
  });
  it('shows sparse and empty states without fabricating latency', async () => {
    api.overview.mockResolvedValue(overviewData(0, '24h', []));
    api.modules.mockResolvedValue({ items: [] });
    api.trend.mockResolvedValue({ items: [] });
    api.alerts.mockResolvedValue({ items: [] });
    const root = await mount();
    expect(root.textContent).toContain(labels.noRequests);
    expect(root.textContent).toContain(labels.noEvents);
    expect(root.querySelector('[data-metric="p95"] .monitor-value')?.textContent).toContain('—');
    expect(root.querySelector('[data-testid="trend-chart"]')).toBeNull();
    expect(root.textContent).toContain(labels.healthUnknown);
  });
  it('shows every node from the overview and flags the cluster when any node has a dependency down', async () => {
    api.overview.mockResolvedValue(
      overviewData(42, '24h', [
        { ...hostSample('node-a'), diskPercent: 12 },
        { ...hostSample('node-b'), diskPercent: 91, databaseAvailable: false },
      ]),
    );
    const root = await mount();
    // The first node is shown, but the header reflects node-b's database outage.
    expect(root.textContent).toContain(labels.healthUnavailable);
    expect(root.querySelector('.monitor-host .ant-select')?.textContent).toContain('node-a');
    root
      .querySelector('.monitor-host .ant-select-selector')
      ?.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    document.querySelector<HTMLElement>('.ant-select-item-option[title="node-b"]')?.click();
    await flush();
    expect(root.querySelector('.monitor-host .ant-select')?.textContent).toContain('node-b');
    expect(root.textContent).toContain('91%');
    button(root, labels.viewResources)?.click();
    await flush();
    expect(root.querySelector('.monitor-detail')?.textContent).toContain('node-b');
  });
});
