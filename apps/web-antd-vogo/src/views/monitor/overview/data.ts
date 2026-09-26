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
}

/** Keep absent buckets as gaps: neither missing samples nor idle buckets have a 0 ms latency. */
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
    });
  }
  return result;
}

export function latestHostSamples(items: MonitorOperationsApi.HostTrendItem[]) {
  const instances = new Map<string, MonitorOperationsApi.HostTrendItem>();
  for (const item of items) {
    if (!item.instanceId || !Number.isFinite(Date.parse(item.at))) continue;
    const existing = instances.get(item.instanceId);
    if (!existing || Date.parse(item.at) > Date.parse(existing.at))
      instances.set(item.instanceId, item);
  }
  return [...instances.values()].toSorted((a, b) => a.instanceId.localeCompare(b.instanceId));
}

export function hostSampleState(
  sample: MonitorOperationsApi.HostTrendItem | undefined,
  now: number,
) {
  if (!sample || !Number.isFinite(Date.parse(sample.at))) return 'unknown';
  // A timestamp is displayed alongside the sample; stale readings must not imply current health.
  if (now - Date.parse(sample.at) > 5 * 60_000) return 'stale';
  if (sample.available === false) return 'unavailable';
  return sample.available === true ? 'healthy' : 'unknown';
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
