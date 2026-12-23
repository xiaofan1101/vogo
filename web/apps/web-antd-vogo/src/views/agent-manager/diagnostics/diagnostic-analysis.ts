import type { AgentManagerApi } from '#/api/agent-manager';

export type DiagnosticThresholdReason =
  | 'cpuCritical'
  | 'cpuWarning'
  | 'deadLettersPresent'
  | 'metricsUnavailable'
  | 'queuePersisting'
  | 'reconnectIncreasing'
  | 'rttHigh';
export type DiagnosticThresholdStatus = 'critical' | 'healthy' | 'warning';
export type TrendMetric =
  | 'cpuPercent'
  | 'hostCpuPercent'
  | 'hostMemoryPercent'
  | 'memoryBytes'
  | 'queueDepth'
  | 'websocketRttMs';

/** 趋势线上的一个点，x、y 是图里的百分比坐标。 */
export interface TrendLinePoint {
  value: number;
  x: number;
  y: number;
}

export interface DiagnosticThresholdResult {
  reasons: DiagnosticThresholdReason[];
  status: DiagnosticThresholdStatus;
}

function numberValue(value: null | number | string | undefined) {
  const parsed = Number(value ?? 0);
  return Number.isFinite(parsed) ? parsed : 0;
}

/**
 * 把后端按时间段汇总的点换成折线坐标：横轴按时间摆，没有样本的时段留出空档的宽度。
 * 没有查看采集时间的权限时拿不到时间，各点按先后等距摆放。
 */
export function buildDiagnosticTrend(
  analysis: AgentManagerApi.DiagnosticAnalysis | undefined,
  metric: TrendMetric,
): TrendLinePoint[] {
  const values = (analysis?.points ?? []).flatMap((point) => {
    const rawValue = point[metric];
    return rawValue === null || rawValue === undefined
      ? []
      : [{ at: Date.parse(point.at), value: numberValue(rawValue) }];
  });
  if (!analysis || values.length === 0) return [];
  const minimum = Math.min(...values.map((item) => item.value));
  const maximum = Math.max(...values.map((item) => item.value));
  const range = maximum - minimum;
  const start = Date.parse(analysis.from);
  // 点落在每一段的开头，最后一段的开头对应最右边。
  const span = Date.parse(analysis.to) - start - analysis.bucketSeconds * 1000;
  const evenX = (index: number) => (values.length > 1 ? (index / (values.length - 1)) * 100 : 50);
  return values.map((item, index) => ({
    value: item.value,
    x: span > 0 ? Math.min(100, ((item.at - start) / span) * 100) : evenX(index),
    y: range ? 100 - ((item.value - minimum) / range) * 100 : 50,
  }));
}

/** 用最近几条样本（新的在前）和范围内第一条样本的重连次数，对照产品默认阈值给出状态。 */
export function evaluateDiagnosticThresholds(
  analysis: Pick<AgentManagerApi.DiagnosticAnalysis, 'firstReconnectCount' | 'recent'> | undefined,
): DiagnosticThresholdResult {
  const recent = analysis?.recent ?? [];
  const latest = recent[0];
  if (!latest) return { reasons: [], status: 'healthy' };

  const reasons: DiagnosticThresholdReason[] = [];
  let status: DiagnosticThresholdStatus = 'healthy';
  if (latest.cpuPercent !== null && latest.cpuPercent >= 95) {
    reasons.push('cpuCritical');
    status = 'critical';
  } else if (latest.cpuPercent !== null && latest.cpuPercent >= 80) {
    reasons.push('cpuWarning');
    status = 'warning';
  }
  if (latest.websocketRttMs !== null && numberValue(latest.websocketRttMs) >= 1000) {
    reasons.push('rttHigh');
    if (status === 'healthy') status = 'warning';
  }
  if (latest.deadLetterItems > 0) {
    reasons.push('deadLettersPresent');
    status = 'critical';
  }
  if (
    latest.unavailableMetrics?.some((metric) => ['cpuPercent', 'websocketRttMs'].includes(metric))
  ) {
    reasons.push('metricsUnavailable');
    if (status === 'healthy') status = 'warning';
  }

  if (recent.length === 3 && recent.every((sample) => sample.queueDepth > 0)) {
    reasons.push('queuePersisting');
    if (status === 'healthy') status = 'warning';
  }
  if (numberValue(latest.reconnectCount) > numberValue(analysis?.firstReconnectCount)) {
    reasons.push('reconnectIncreasing');
    if (status === 'healthy') status = 'warning';
  }
  return { reasons, status };
}
