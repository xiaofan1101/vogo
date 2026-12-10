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
export type TrendMetric = 'cpuPercent' | 'memoryBytes' | 'queueDepth' | 'websocketRttMs';

export interface DiagnosticTrendPoint {
  collectedAt: string;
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

function chronological(samples: AgentManagerApi.DiagnosticSample[]) {
  return samples.toSorted(
    (left, right) => Date.parse(left.collectedAt) - Date.parse(right.collectedAt),
  );
}

export function buildDiagnosticTrend(
  samples: AgentManagerApi.DiagnosticSample[],
  metric: TrendMetric,
): DiagnosticTrendPoint[] {
  const values = chronological(samples).flatMap((sample) => {
    const rawValue = sample[metric];
    return rawValue === null || rawValue === undefined
      ? []
      : [{ collectedAt: sample.collectedAt, value: numberValue(rawValue) }];
  });
  if (values.length === 0) return [];
  const minimum = Math.min(...values.map((item) => item.value));
  const maximum = Math.max(...values.map((item) => item.value));
  const range = maximum - minimum;
  const lastIndex = values.length - 1;
  return values.map((item, index) => ({
    ...item,
    x: lastIndex ? (index / lastIndex) * 100 : 50,
    y: range ? 100 - ((item.value - minimum) / range) * 100 : 50,
  }));
}

export function evaluateDiagnosticThresholds(
  samples: AgentManagerApi.DiagnosticSample[],
): DiagnosticThresholdResult {
  const ordered = chronological(samples);
  const latest = ordered.at(-1);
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

  const recentQueue = ordered.slice(-3);
  if (recentQueue.length === 3 && recentQueue.every((sample) => sample.queueDepth > 0)) {
    reasons.push('queuePersisting');
    if (status === 'healthy') status = 'warning';
  }
  if (
    ordered.length > 1 &&
    numberValue(latest.reconnectCount) > numberValue(ordered[0]?.reconnectCount)
  ) {
    reasons.push('reconnectIncreasing');
    if (status === 'healthy') status = 'warning';
  }
  return { reasons, status };
}
