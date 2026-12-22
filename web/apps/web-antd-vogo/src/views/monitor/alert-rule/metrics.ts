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
