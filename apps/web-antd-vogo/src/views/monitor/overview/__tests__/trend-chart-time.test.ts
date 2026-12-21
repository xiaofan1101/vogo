import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { createApp, h, nextTick } from 'vue';

import { setCurrentTimezone } from '@vben/utils';

import { afterEach, describe, expect, it, vi } from 'vitest';

import TrendChart from '../trend-chart.vue';

type Formatter = (value: unknown) => string;
interface RenderedOptions {
  tooltip: { formatter: Formatter };
  xAxis: { axisLabel: { formatter: Formatter } }[];
}

const chart = vi.hoisted(() => ({ options: undefined as unknown }));
vi.mock('@vben/plugins/echarts', () => ({
  EchartsUI: { render: () => null },
  useEcharts: () => ({
    renderEcharts: async (options: unknown) => {
      chart.options = options;
    },
  }),
}));
vi.mock('@vben/preferences', async () => {
  const { ref } = await import('vue');
  return {
    preferences: { theme: { colorPrimary: '#3168ee', fontSize: 16 } },
    usePreferences: () => ({ isDark: ref(false), locale: ref('zh-CN') }),
  };
});
vi.mock('#/locales', () => ({ $t: (key: string) => key }));

// 2026-12-09 03:30:47 UTC，在 Kiritimati（UTC+14）是 12 月 9 日 17:30:47。
const AT = Date.parse('2026-12-09T03:30:47Z');
const cleanups: (() => void)[] = [];

async function mountChart(range: MonitorOperationsApi.TimeRange) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () =>
      h(TrendChart, { points: [{ at: AT, p95: 12, requests: 3, errorRate: 0 }], range }),
  });
  app.mount(host);
  cleanups.push(() => {
    app.unmount();
    host.remove();
  });
  await nextTick();
  await nextTick();
  return { host, options: chart.options as RenderedOptions };
}

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  setCurrentTimezone();
});

describe('monitor trend chart time labels', () => {
  it('labels times in the interface time zone like the rest of the pages', async () => {
    // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
    setCurrentTimezone('Pacific/Kiritimati');

    const { host, options } = await mountChart('24h');

    expect(options.xAxis[1]!.axisLabel.formatter(String(AT))).toBe('17:30');
    expect(options.tooltip.formatter([{ dataIndex: 0 }])).toContain('12-09 17:30');
    expect(host.querySelector('tbody td')?.textContent).toBe('12-09 17:30');
  });

  it('labels longer ranges by day in the interface time zone', async () => {
    setCurrentTimezone('Pacific/Kiritimati');

    const { options } = await mountChart('7d');

    expect(options.xAxis[1]!.axisLabel.formatter(String(AT))).toBe('12-09');
  });
});
