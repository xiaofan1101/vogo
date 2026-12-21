import type { Slots } from 'vue';

import { createApp, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import core from '../../../../locales/langs/zh-CN/core.json';
import dashboard from '../../../../locales/langs/zh-CN/monitor-dashboard.json';
import operations from '../../../../locales/langs/zh-CN/operations.json';
import RequestAnalysis from '../index.vue';

const api = vi.hoisted(() => ({
  trend: vi.fn(),
  slow: vi.fn(),
  modules: vi.fn(),
  chart: vi.fn(),
  hasAccess: vi.fn(),
}));
vi.mock('#/api/monitor/operations', () => ({
  getRequestTrendApi: api.trend,
  getRequestModulesApi: api.modules,
  getSlowRoutesApi: api.slow,
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: api.hasAccess }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { template: '<i />' } }));
vi.mock('@vben/plugins/echarts', () => ({
  EchartsUI: { render: () => null },
  useEcharts: () => ({ renderEcharts: api.chart }),
}));
vi.mock('@vben/preferences', async () => {
  const { ref } = await import('vue');
  return {
    preferences: { theme: { colorPrimary: '#3168ee', fontSize: 16 } },
    usePreferences: () => ({ isDark: ref(false) }),
  };
});
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    inheritAttrs: false,
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => [slots.extra?.(), slots.default?.()];
    },
  },
}));
vi.mock('#/locales', () => {
  function message(key: string) {
    let value: unknown = { core, 'monitor-dashboard': dashboard, operations };
    for (const part of key.split('.')) {
      if (!value || typeof value !== 'object') return undefined;
      value = Reflect.get(value, part);
    }
    return typeof value === 'string' ? value : undefined;
  }
  return {
    $te: (key: string) => Boolean(message(key)),
    $t: (key: string, params: Record<string, string> = {}) =>
      message(key)?.replaceAll(/\{(\w+)\}/g, (_, name) => params[name] ?? '') ?? key,
  };
});

const point = {
  at: '2026-12-09T03:00:00Z',
  requestCount: 1200,
  errorCount: 12,
  errorRate: 1,
  averageMs: 25,
  p95Ms: 84,
};
const slow = {
  method: 'GET',
  route: '/sample',
  slowCount: 5,
  requestCount: 68,
  p95Ms: 850,
  maximumMs: 960,
  averageMs: 331,
};
let unmount: () => void;
async function flush() {
  await nextTick();
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}
async function mount() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(RequestAnalysis);
  app.use(Antd);
  app.mount(host);
  unmount = () => app.unmount();
  await flush();
  return host;
}
function item(root: ParentNode, selector: string, name: string) {
  const found = [...root.querySelectorAll<HTMLElement>(selector)].find((el) =>
    el.textContent?.includes(name),
  );
  if (!found) throw new Error(`Missing control ${name}`);
  return found;
}
function values() {
  return api.chart.mock.lastCall?.[0].series[0].data;
}
beforeEach(() => {
  vi.resetAllMocks();
  api.hasAccess.mockImplementation((codes: string[]) => codes.includes('monitor:request:view'));
  api.trend.mockResolvedValue({
    items: [
      point,
      { ...point, at: '2026-12-09T05:00:00Z', requestCount: 0, p95Ms: 0, errorRate: 0 },
    ],
  });
  api.slow.mockResolvedValue({ items: [slow, { ...slow, method: 'POST' }] });
  api.modules.mockResolvedValue({
    items: [
      { module: 'reviews', requestCount: 2345, errorCount: 2, errorRate: 0.09, p95Ms: 125 },
      { module: 'member', requestCount: 896, errorCount: 0, errorRate: 0, p95Ms: 63 },
    ],
  });
});
afterEach(() => {
  unmount?.();
  document.body.replaceChildren();
});

describe('request analysis', () => {
  it('does not fetch or render request data without request view access', async () => {
    api.hasAccess.mockReturnValue(false);
    const host = await mount();
    expect(host.querySelector('[role="tab"]')).toBeNull();
    for (const request of [api.trend, api.slow, api.modules]) {
      expect(request).not.toHaveBeenCalled();
    }
  });

  it('shows an empty trend without suppressing the rankings', async () => {
    api.trend.mockResolvedValue({ items: [] });
    const host = await mount();
    expect(api.chart).not.toHaveBeenCalled();
    expect(host.textContent).toContain(dashboard.noSamples);
    expect(item(host, 'button', '趋势明细').hasAttribute('disabled')).toBe(true);
    expect(host.textContent).toContain('/sample');
  });

  it('keeps one ranking visible and switches metrics without refetching or losing gaps', async () => {
    const host = await mount();
    expect(values()).toEqual([1200, null, 0]);
    expect(host.querySelector('section [role="img"]')?.getAttribute('aria-label')).toContain(
      '峰值 1,200',
    );
    expect(host.querySelectorAll('[role="tab"]')).toHaveLength(2);
    expect(host.textContent).toContain('GET');
    expect(host.textContent).toContain('POST');
    const keys = [...host.querySelectorAll<HTMLElement>('tr[data-row-key]')].map(
      (row) => row.dataset.rowKey,
    );
    expect(new Set(keys).size).toBe(2);
    expect(host.textContent).not.toContain('reviews');
    item(host, '.ant-segmented-item', 'P95').click();
    await flush();
    expect(values()).toEqual([84, null, null]);
    item(host, '.ant-segmented-item', '错误率').click();
    await flush();
    expect(values()).toEqual([1, null, null]);
    item(host, '[role="tab"]', '模块请求排行').click();
    await flush();
    expect(host.textContent).toContain('reviews');
    expect(host.textContent).toContain('会员服务（member）');
    expect(host.textContent).not.toContain('/sample');
    expect(host.textContent).toContain('0.09%');
    item(host, 'button', '趋势明细').click();
    await flush();
    expect(document.querySelector('.ant-drawer')?.textContent).toContain('1,200');
    expect(document.querySelector('.ant-drawer')?.textContent).toContain('84 ms');
    for (const request of [api.trend, api.slow, api.modules]) {
      expect(request).toHaveBeenCalledExactlyOnceWith('24h');
    }
  });

  it('retains the selected ranking and ignores a response from the previous time range', async () => {
    const previous = Promise.withResolvers<{ items: (typeof point)[] }>();
    api.trend.mockReturnValueOnce(previous.promise);
    api.trend.mockResolvedValue({ items: [{ ...point, requestCount: 918 }] });
    const host = await mount();
    item(host, '[role="tab"]', '模块请求排行').click();
    host
      .querySelector('.ant-select-selector')
      ?.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    item(document, '.ant-select-item-option', '最近 7 天').click();
    await flush();
    previous.resolve({ items: [point] });
    await flush();
    expect(values()).toEqual([918]);
    expect(host.querySelector('[role="tab"][aria-selected="true"]')?.textContent).toContain(
      '模块请求排行',
    );
    item(host, 'button', 'common.refresh').click();
    await flush();
    for (const request of [api.trend, api.slow, api.modules]) {
      expect(request.mock.calls).toEqual([['24h'], ['7d'], ['7d']]);
    }
  });

  it('keeps the chart and other ranking available when one request fails', async () => {
    api.slow.mockRejectedValueOnce(new Error('unavailable'));
    const host = await mount();
    expect(host.textContent).toContain(dashboard.loadFailed);
    expect(values()).toEqual([1200, null, 0]);
    item(host, '[role="tab"]', '模块请求排行').click();
    await flush();
    expect(host.textContent).toContain('reviews');
    expect(host.textContent).not.toContain(dashboard.loadFailed);
    item(host, '[role="tab"]', '慢接口排行').click();
    await flush();
    item(host, 'button', dashboard.retry).click();
    await flush();
    expect(host.textContent).toContain('/sample');
    expect(host.textContent).not.toContain(dashboard.loadFailed);
  });
});
