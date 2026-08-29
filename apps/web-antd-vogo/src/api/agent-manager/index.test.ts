import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));

vi.mock('#/api/request', () => ({
  requestClient: {
    get: mocks.get,
  },
}));

import { getAgentDiagnosticAnalysisApi } from '.';

describe('Agent Manager diagnostic analysis API', () => {
  beforeEach(() => {
    mocks.get.mockReset();
  });

  it('loads at most the newest 2,000 samples and reports truncation', async () => {
    mocks.get.mockImplementation((_url: string, options: { params: { page: number } }) => ({
      items: Array.from({ length: 200 }, (_, index) => ({
        id: `${options.params.page}-${index}`,
      })),
      total: 5_000,
    }));

    const result = await getAgentDiagnosticAnalysisApi({ nodeId: 'node-1' });

    expect(result.items).toHaveLength(2_000);
    expect(result.total).toBe(5_000);
    expect(result.truncated).toBe(true);
    expect(mocks.get).toHaveBeenCalledTimes(10);
    expect(mocks.get.mock.calls.every(([, options]) => options.params.pageSize <= 200)).toBe(true);
  });

  it('stops when every matching sample has been loaded', async () => {
    mocks.get
      .mockResolvedValueOnce({ items: Array.from({ length: 200 }, () => ({})), total: 250 })
      .mockResolvedValueOnce({ items: Array.from({ length: 50 }, () => ({})), total: 250 });

    const result = await getAgentDiagnosticAnalysisApi({ nodeId: 'node-1' });

    expect(result.items).toHaveLength(250);
    expect(result.total).toBe(250);
    expect(result.truncated).toBe(false);
    expect(mocks.get).toHaveBeenCalledTimes(2);
  });
});
