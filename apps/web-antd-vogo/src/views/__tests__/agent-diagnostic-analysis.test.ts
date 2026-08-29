import type { AgentManagerApi } from '#/api/agent-manager';

import { describe, expect, it } from 'vitest';

import {
  buildDiagnosticTrend,
  evaluateDiagnosticThresholds,
} from '../agent-manager/diagnostics/diagnostic-analysis';

function sample(
  overrides: Partial<AgentManagerApi.DiagnosticSample> = {},
): AgentManagerApi.DiagnosticSample {
  return {
    agentId: 'agent-1',
    agentName: 'Agent 1',
    agentType: 'task',
    collectedAt: '2026-08-29T01:00:00Z',
    cpuPercent: 10,
    deadLetterItems: 0,
    diskFreeBytes: '1024',
    environmentId: 'env-1',
    environmentName: 'Production',
    gcPauseNs: '0',
    goroutines: 10,
    handlerMetrics: {},
    heapBytes: '256',
    id: 'sample-1',
    memoryBytes: '512',
    nodeId: 'node-1',
    openFds: 5,
    outboxItems: 0,
    queueDepth: 0,
    reconnectCount: '0',
    runningTasks: 0,
    spoolBytes: '0',
    unavailableMetrics: [],
    websocketRttMs: '10',
    ...overrides,
  };
}

describe('Agent diagnostic analysis', () => {
  it('evaluates the explicitly documented product-default thresholds', () => {
    const result = evaluateDiagnosticThresholds([
      sample({
        collectedAt: '2026-08-29T01:02:00Z',
        cpuPercent: 96,
        deadLetterItems: 1,
        queueDepth: 2,
        reconnectCount: '2',
        websocketRttMs: '1200',
      }),
      sample({
        collectedAt: '2026-08-29T01:01:00Z',
        queueDepth: 1,
        reconnectCount: '1',
      }),
      sample({ queueDepth: 1, reconnectCount: '0' }),
    ]);

    expect(result.status).toBe('critical');
    expect(result.reasons).toEqual(
      expect.arrayContaining([
        'cpuCritical',
        'deadLettersPresent',
        'queuePersisting',
        'reconnectIncreasing',
        'rttHigh',
      ]),
    );
  });

  it('sorts trend samples chronologically and normalizes coordinates', () => {
    const points = buildDiagnosticTrend(
      [
        sample({ collectedAt: '2026-08-29T01:02:00Z', cpuPercent: 30 }),
        sample({ collectedAt: '2026-08-29T01:00:00Z', cpuPercent: 10 }),
        sample({ collectedAt: '2026-08-29T01:01:00Z', cpuPercent: 20 }),
      ],
      'cpuPercent',
    );

    expect(points.map((point) => point.value)).toEqual([10, 20, 30]);
    expect(points[0]?.x).toBe(0);
    expect(points.at(-1)?.x).toBe(100);
    expect(points.every((point) => point.y >= 0 && point.y <= 100)).toBe(true);
  });

  it('does not turn explicitly unavailable metrics into synthetic zero values', () => {
    const points = buildDiagnosticTrend(
      [
        sample({ collectedAt: '2026-08-29T01:00:00Z', cpuPercent: null }),
        sample({ collectedAt: '2026-08-29T01:01:00Z', cpuPercent: 25 }),
      ],
      'cpuPercent',
    );

    expect(points.map((point) => point.value)).toEqual([25]);
  });

  it('does not report healthy when threshold inputs are explicitly unavailable', () => {
    const result = evaluateDiagnosticThresholds([
      sample({
        cpuPercent: null,
        unavailableMetrics: ['cpuPercent', 'websocketRttMs'],
        websocketRttMs: null,
      }),
    ]);

    expect(result.status).toBe('warning');
    expect(result.reasons).toContain('metricsUnavailable');
  });
});
