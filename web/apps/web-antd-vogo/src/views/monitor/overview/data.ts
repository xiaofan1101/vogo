import type { MonitorOperationsApi } from '#/api/monitor/operations';

export const rangeIntervals: Record<MonitorOperationsApi.TimeRange, number> = {
  '1h': 5 * 60_000,
  '24h': 60 * 60_000,
  '7d': 6 * 60 * 60_000,
  '30d': 24 * 60 * 60_000,
};

export function isMetric(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0;
}

export function formatMetric(value: unknown, digits = 0) {
  return isMetric(value) ? value.toLocaleString('en-US', { maximumFractionDigits: digits }) : '—';
}

export function formatPercent(value: unknown) {
  if (!isMetric(value)) return '—';
  return value > 0 && value < 0.01 ? '<0.01%' : `${value.toFixed(2)}%`;
}

export function trendStatistics(items: MonitorOperationsApi.RequestTrendItem[]) {
  if (items.length === 0) return {};
  const requests = items.reduce((sum, item) => sum + item.requestCount, 0);
  const duration = items.reduce((sum, item) => sum + item.averageMs * item.requestCount, 0);
  return {
    average: requests > 0 && Number.isFinite(duration) ? duration / requests : undefined,
    errors: items.every((item) => isMetric(item.errorCount))
      ? items.reduce((sum, item) => sum + item.errorCount, 0)
      : undefined,
    peak: items.every((item) => isMetric(item.requestCount))
      ? Math.max(...items.map((item) => item.requestCount))
      : undefined,
  };
}

export interface TrendPoint {
  at: number;
  requests: null | number;
  p95: null | number;
  errorRate: null | number;
}

/** 缺失的时间段保留断点。没有请求时，耗时和错误率都没有样本。 */
export function buildTrendPoints(
  items: MonitorOperationsApi.RequestTrendItem[],
  range: MonitorOperationsApi.TimeRange,
  bounds?: Pick<MonitorOperationsApi.Overview, 'since' | 'until'>,
): TrendPoint[] {
  const byTime = new Map(
    items
      .filter((item) => Number.isFinite(Date.parse(item.at)))
      .map((item) => [Date.parse(item.at), item]),
  );
  if (byTime.size === 0) return [];
  const interval = rangeIntervals[range];
  const times = [...byTime.keys()];
  const since = bounds ? Date.parse(bounds.since) : Math.min(...times);
  const until = bounds ? Date.parse(bounds.until) - 1 : Math.max(...times);
  if (!Number.isFinite(since) || !Number.isFinite(until) || until < since) return [];
  const result: TrendPoint[] = [];
  // Align with timestamps returned by date_bin; its origin follows the database timezone.
  const origin = Math.min(...times);
  const firstBucket = origin + Math.floor((since - origin) / interval) * interval;
  for (let at = firstBucket; at <= until; at += interval) {
    const item = byTime.get(at);
    result.push({
      at,
      requests: isMetric(item?.requestCount) ? item.requestCount : null,
      p95: item && item.requestCount > 0 && isMetric(item.p95Ms) ? item.p95Ms : null,
      errorRate: item && item.requestCount > 0 && isMetric(item.errorRate) ? item.errorRate : null,
    });
  }
  return result;
}

/** Field permissions may hide a node's identity or sample time; such rows cannot be shown or judged. */
export function listedHostSamples(items: MonitorOperationsApi.HostTrendItem[]) {
  return items.filter((item) => item.instanceId && Number.isFinite(Date.parse(item.at)));
}

export function hostSampleState(
  sample: MonitorOperationsApi.HostTrendItem | undefined,
  now: number,
) {
  if (!sample || !Number.isFinite(Date.parse(sample.at))) return 'unknown';
  // A timestamp is displayed alongside the sample; stale readings must not imply current health.
  if (now - Date.parse(sample.at) > 5 * 60_000) return 'stale';
  return sample.available ? 'healthy' : 'unavailable';
}

export type ModuleSort = 'errorRate' | 'p95Ms' | 'requestCount';

export function sortModules(items: MonitorOperationsApi.ModuleItem[], sort: ModuleSort) {
  return items.toSorted((a, b) => {
    const first = isMetric(a[sort]) ? a[sort] : -1;
    const second = isMetric(b[sort]) ? b[sort] : -1;
    return second - first || a.module.localeCompare(b.module);
  });
}

export function recentIncidents(items: MonitorOperationsApi.AlertIncidentItem[]) {
  const priority: Record<string, number> = { firing: 0, acknowledged: 1, resolved: 2 };
  return [...new Map(items.map((item) => [item.id, item])).values()]
    .toSorted(
      (a, b) =>
        (priority[a.status] ?? 3) - (priority[b.status] ?? 3) ||
        Date.parse(b.lastSeenAt || b.createdAt) - Date.parse(a.lastSeenAt || a.createdAt),
    )
    .slice(0, 3);
}
