import type { evaluateDiagnosticThresholds } from './diagnostic-analysis';

import type { AgentManagerApi } from '#/api/agent-manager';

/** 节点对比表的一行：每个节点取所选时间范围内的样本汇总。 */
export interface ComparisonRow {
  environmentName: string;
  latest?: AgentManagerApi.DiagnosticSample;
  nodeId: string;
  nodeName: string;
  sampleCount: number;
  status: 'unavailable' | ReturnType<typeof evaluateDiagnosticThresholds>['status'];
  total: number;
  truncated: boolean;
}

export function numberValue(value: null | number | string | undefined) {
  const parsed = Number(value ?? 0);
  return Number.isFinite(parsed) ? parsed : 0;
}

export function formatBytes(value: null | number | string | undefined) {
  let bytes = numberValue(value);
  if (bytes <= 0) return '0 B';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let unit = 0;
  while (bytes >= 1024 && unit < units.length - 1) {
    bytes /= 1024;
    unit += 1;
  }
  return `${bytes.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`;
}

export function formatOptionalBytes(value: null | number | string | undefined) {
  return value === null || value === undefined ? '-' : formatBytes(value);
}

export function formatNanoseconds(value: null | number | string | undefined) {
  return `${(numberValue(value) / 1_000_000).toFixed(2)} ms`;
}

export function formatHandlerMetrics(value: null | Record<string, unknown> | undefined) {
  return JSON.stringify(value ?? {}, undefined, 2);
}

export function thresholdColor(status: ComparisonRow['status']): string {
  return { critical: 'red', healthy: 'green', unavailable: 'default', warning: 'orange' }[status];
}
