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
  'agent.offline_seconds',
  'job.queue_wait_seconds',
] as const;

/** 时长类指标：没有离线、没有排队时是 0，所以只能用大于、大于等于。选中时带出默认阈值（秒）。 */
export const DURATION_METRICS: Record<string, { hint: string; threshold: number }> = {
  'agent.offline_seconds': { hint: 'agentOfflineHint', threshold: 180 },
  'job.queue_wait_seconds': { hint: 'jobQueueHint', threshold: 600 },
};

const COMPARATORS = ['>', '>=', '<', '<=', '=', '!='];

/** 指标能用的比较方式。 */
export function comparatorsOf(metric: string): string[] {
  return metric in DURATION_METRICS ? ['>=', '>'] : COMPARATORS;
}

/** 统计窗口对这个指标有没有用：这几个指标看的是现在已经等了多久。 */
export function usesWindow(metric: string): boolean {
  return metric !== 'queue.backlog_seconds' && !(metric in DURATION_METRICS);
}
