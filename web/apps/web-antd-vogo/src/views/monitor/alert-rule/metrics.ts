import { $t, $te } from '#/locales';

// 与后端 monitorAlertMetrics 保持一致。
export const ALERT_METRICS = [
  'request.error_rate',
  'request.p95_ms',
  'host.cpu_percent',
  'host.memory_percent',
  'host.disk_percent',
  'database.available',
  'redis.available',
  'telemetry.dropped',
  'cron.failed_count',
  'queue.backlog_seconds',
] as const;

// 文案 key 不能含点，否则会被当成嵌套路径。
export function alertMetricLabelKey(metric: string): string {
  return `operations.alert.metrics.${metric.replaceAll('.', '_')}`;
}

export function alertMetricLabel(metric: string): string {
  const key = alertMetricLabelKey(metric);
  return $te(key) ? $t(key) : metric;
}
