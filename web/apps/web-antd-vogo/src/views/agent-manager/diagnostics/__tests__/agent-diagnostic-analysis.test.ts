import type { AgentManagerApi } from '#/api/agent-manager';

import { describe, expect, it } from 'vitest';

import { buildDiagnosticTrend, evaluateDiagnosticThresholds } from '../diagnostic-analysis';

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

function point(
  at: string,
  overrides: Partial<AgentManagerApi.DiagnosticTrendPoint> = {},
): AgentManagerApi.DiagnosticTrendPoint {
  return {
    at,
    cpuPercent: 10,
    hostCpuPercent: 80,
    hostMemoryPercent: 25,
    memoryBytes: '512',
    queueDepth: 0,
    websocketRttMs: '10',
    ...overrides,
  };
}

function analysis(
  points: AgentManagerApi.DiagnosticTrendPoint[],
): AgentManagerApi.DiagnosticAnalysis {
  return {
    bucketSeconds: 60,
    firstReconnectCount: '0',
    from: '2026-08-29T01:00:00Z',
    points,
    recent: [],
    sampleCount: points.length,
    to: '2026-08-29T01:05:00Z',
  };
}

describe('agent diagnostic analysis', () => {
  it('evaluates the explicitly documented product-default thresholds', () => {
    const result = evaluateDiagnosticThresholds({
      firstReconnectCount: '0',
      recent: [
        sample({
          cpuPercent: 96,
          deadLetterItems: 1,
          queueDepth: 2,
          reconnectCount: '2',
          websocketRttMs: '1200',
        }),
        sample({ queueDepth: 1, reconnectCount: '1' }),
        sample({ queueDepth: 1, reconnectCount: '0' }),
      ],
    });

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

  it('places trend points by time, so a period without samples keeps its width', () => {
    const points = buildDiagnosticTrend(
      analysis([
        point('2026-08-29T01:00:00Z', { cpuPercent: 10 }),
        point('2026-08-29T01:01:00Z', { cpuPercent: 30 }),
        point('2026-08-29T01:04:00Z', { cpuPercent: 20 }),
      ]),
      'cpuPercent',
    );

    expect(points).toEqual([
      { value: 10, x: 0, y: 100 },
      { value: 30, x: 25, y: 0 },
      { value: 20, x: 100, y: 50 },
    ]);
  });

  it('spaces points evenly when the user may not see the collection time', () => {
    const points = buildDiagnosticTrend(
      {
        ...analysis([
          point('', { cpuPercent: 10 }),
          point('', { cpuPercent: 30 }),
          point('', { cpuPercent: 20 }),
        ]),
        from: '',
        to: '',
      },
      'cpuPercent',
    );

    expect(points.map((item) => item.x)).toEqual([0, 50, 100]);
  });

  it('does not turn explicitly unavailable metrics into synthetic zero values', () => {
    const points = buildDiagnosticTrend(
      analysis([
        point('2026-08-29T01:00:00Z', { cpuPercent: null }),
        point('2026-08-29T01:01:00Z', { cpuPercent: 25 }),
      ]),
      'cpuPercent',
    );

    expect(points.map((item) => item.value)).toEqual([25]);
  });

  it('does not report healthy when threshold inputs are explicitly unavailable', () => {
    const result = evaluateDiagnosticThresholds({
      firstReconnectCount: '0',
      recent: [
        sample({
          cpuPercent: null,
          unavailableMetrics: ['cpuPercent', 'websocketRttMs'],
          websocketRttMs: null,
        }),
      ],
    });

    expect(result.status).toBe('warning');
    expect(result.reasons).toContain('metricsUnavailable');
  });
});
