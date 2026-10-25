import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

import { ALERT_METRICS } from '../monitor/alert-rule/metrics';

const root = process.cwd();

function backendMetrics() {
  const source = readFileSync(
    join(root, 'apps/server/internal/service/monitor/monitor_alert.go'),
    'utf8',
  );
  const block = source.slice(source.indexOf('var monitorAlertMetrics'));
  const body = block.slice(0, block.indexOf('\n}'));
  return [...body.matchAll(/"([a-z_.0-9]+)": \{\}/g)].map((match) => match[1]);
}

describe('alert rule metrics', () => {
  it('offers every metric the server evaluates, including task failures and queue backlog', () => {
    expect([...ALERT_METRICS].toSorted()).toEqual(backendMetrics().toSorted());
    expect(ALERT_METRICS).toContain('cron.failed_count');
    expect(ALERT_METRICS).toContain('queue.backlog_seconds');
  });

  it('names every metric in both locales', () => {
    for (const locale of ['zh-CN', 'en-US']) {
      const messages = JSON.parse(
        readFileSync(
          join(root, `apps/web-antd-vogo/src/locales/langs/${locale}/operations.json`),
          'utf8',
        ),
      );
      for (const metric of ALERT_METRICS) {
        expect(
          messages.alert.metrics?.[metric.replaceAll('.', '_')],
          `${locale} ${metric}`,
        ).toBeTruthy();
      }
    }
  });
});
