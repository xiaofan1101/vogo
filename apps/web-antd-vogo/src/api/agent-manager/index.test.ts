import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ download: vi.fn(), get: vi.fn() }));

vi.mock('#/api/request', () => ({
  requestClient: {
    download: mocks.download,
    get: mocks.get,
  },
}));

import {
  downloadAgentPackageApi,
  getAgentConfigurationsApi,
  getAgentConnectionsApi,
  getAgentDiagnosticAnalysisApi,
  getAgentDiagnosticsApi,
  getAgentNodesApi,
  getAgentPackageReadinessApi,
  getAllAgentNodesApi,
  getCertificateAuthoritiesApi,
  getRuntimeEnvironmentsApi,
} from '.';

describe('Agent Manager resource API', () => {
  beforeEach(() => {
    mocks.get.mockReset();
    mocks.download.mockReset();
  });

  it('reads every Agent Manager resource from its own tenant endpoint', async () => {
    mocks.get.mockResolvedValue({ items: [], total: 0 });

    await getRuntimeEnvironmentsApi();
    await getAgentNodesApi();
    await getAgentConfigurationsApi();
    await getCertificateAuthoritiesApi();
    await getAgentDiagnosticsApi();
    await getAgentConnectionsApi();
    await getAgentPackageReadinessApi('11');

    expect(mocks.get.mock.calls.map(([url]) => url)).toEqual([
      '/admin/agent-manager/environments',
      '/admin/agent-manager/nodes',
      '/admin/agent-manager/configurations',
      '/admin/agent-manager/certificate-authorities',
      '/admin/agent-manager/diagnostics',
      '/admin/agent-manager/connections',
      '/admin/agent-manager/configurations/package-readiness',
    ]);
    expect(mocks.get).toHaveBeenLastCalledWith(
      '/admin/agent-manager/configurations/package-readiness',
      { params: { id: '11' } },
    );
  });

  it('downloads the Agent package as a raw response so the delivery headers stay readable', async () => {
    const params = {
      activation: 'ticket' as const,
      arch: 'amd64' as const,
      id: '11',
      os: 'linux' as const,
      validityMinutes: 30,
    };

    await downloadAgentPackageApi(params);

    expect(mocks.download).toHaveBeenCalledWith('/admin/agent-manager/configurations/package', {
      data: params,
      method: 'POST',
      responseReturn: 'raw',
    });
  });

  it('pages through every Agent node for the node pickers', async () => {
    mocks.get
      .mockResolvedValueOnce({
        items: Array.from({ length: 200 }, (_, index) => ({ id: `${index}` })),
        total: 250,
      })
      .mockResolvedValueOnce({
        items: Array.from({ length: 50 }, (_, index) => ({ id: `${200 + index}` })),
        total: 250,
      });

    const nodes = await getAllAgentNodesApi({ environmentId: 'env-1' });

    expect(nodes).toHaveLength(250);
    expect(mocks.get.mock.calls.map(([, options]) => options.params)).toEqual([
      { environmentId: 'env-1', page: 1, pageSize: 200 },
      { environmentId: 'env-1', page: 2, pageSize: 200 },
    ]);
  });
});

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
