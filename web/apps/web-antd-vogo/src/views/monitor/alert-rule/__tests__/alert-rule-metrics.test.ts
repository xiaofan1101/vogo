import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

import { ALERT_METRICS, comparatorsOf, DURATION_METRICS, usesWindow } from '../metrics';

const root = process.cwd();

function backendMetrics(): string[] {
  const source = readFileSync(
    join(root, '../server/internal/service/monitor/monitor_alert.go'),
    'utf8',
  );
  const block = source.slice(source.indexOf('var monitorAlertMetrics'));
  const body = block.slice(0, block.indexOf('\n}'));
  return [...body.matchAll(/"([a-z_.0-9]+)": +"monitor\./g)].map((match) => match[1] ?? '');
}

describe('alert rule metrics', () => {
  it('offers every metric the server evaluates, including task failures and queue backlog', () => {
    expect([...ALERT_METRICS].toSorted()).toEqual(backendMetrics().toSorted());
    expect(ALERT_METRICS).toContain('cron.failed_count');
    expect(ALERT_METRICS).toContain('queue.backlog_seconds');
  });

  // 没有离线、没有排队时值是 0：用「小于」会一直命中，后端也会拒绝。
  it('only offers greater-than for metrics that measure how long something has lasted', () => {
    for (const metric of Object.keys(DURATION_METRICS)) {
      expect(ALERT_METRICS).toContain(metric);
      expect(comparatorsOf(metric)).toEqual(['>=', '>']);
      expect(usesWindow(metric)).toBe(false);
    }
    expect(comparatorsOf('host.cpu_percent')).toContain('<');
    expect(usesWindow('host.cpu_percent')).toBe(true);
    expect(usesWindow('queue.backlog_seconds')).toBe(false);
  });

  // 告警摘要和导出文件里的指标名、状态名由后端翻译，要和页面上的一字不差。
  it('names every metric and status in every locale, with the same words the server uses', () => {
    const langs = join(root, 'apps/web-antd-vogo/src/locales/langs');
    const read = (path: string) => JSON.parse(readFileSync(path, 'utf8'));
    for (const locale of readdirSync(langs)) {
      const { metrics, ...alert } = read(join(langs, locale, 'operations.json')).alert;
      const server = read(
        join(root, `../server/internal/library/i18n/locales/${locale}/monitor.json`),
      );
      const names = read(
        join(root, `../server/internal/library/i18n/locales/${locale}/export_value.json`),
      );
      for (const status of ['firing', 'acknowledged', 'resolved']) {
        expect(names[`export_value.alert_status.${status}`], locale).toBe(alert[status]);
      }
      for (const metric of ALERT_METRICS) {
        const name = metric.replaceAll('.', '_');
        expect(metrics[name], `${locale} ${metric}`).toBeTruthy();
        expect(server[`monitor.metric_name_${name}`], `${locale} ${metric}`).toBe(metrics[name]);
      }
    }
  });
});
