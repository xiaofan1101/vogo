import { readFileSync } from 'node:fs';

import { describe, expect, it, vi } from 'vitest';

const client = vi.hoisted(() => ({ get: vi.fn(async () => ({})), post: vi.fn(async () => ({})) }));
vi.mock('#/api/request', () => ({ requestClient: client }));
import * as api from '#/api/flow-center';

describe('Flow API contract', () => {
  it('uses authenticated backend routes for every frontend operation', async () => {
    const contract = JSON.parse(
      readFileSync('apps/server/internal/cmd/admin-openapi.json', 'utf8'),
    );
    await Promise.all([
      api.getFlowDefinitionsApi({}),
      api.getFlowDefinitionApi('1'),
      api.saveFlowDefinitionApi({}),
      api.publishFlowDefinitionApi('1', 1),
      api.getFlowOptionsApi('users'),
      api.getFlowInstancesApi({}),
      api.getFlowDetailApi('1', { taskPage: 2, eventPage: 3 }),
      api.startFlowApi({
        definitionId: '1',
        title: '测试',
        priority: 'normal',
        businessKey: '',
        requestKey: 'request_test',
        formData: {},
      }),
      api.actFlowApi({ id: '1', revision: 1, action: 'approve', requestKey: 'action_test' }),
      api.getFlowRuntimeApi(),
      api.saveFlowRuntimeApi({
        enabled: true,
        revision: 1,
        maxActive: 50,
        defaultDueHours: 24,
        reminderMinutes: 240,
        historyDays: 180,
        timeoutEnabled: true,
      }),
      api.getFlowDelegationApi(),
      api.saveFlowDelegationApi({
        enabled: false,
        revision: 1,
        delegateId: '2',
        startsAt: '',
        endsAt: '',
      }),
      api.getFlowHealthApi({}),
    ]);
    const routes: string[] = [];
    for (const method of ['get', 'post'] as const) {
      for (const call of client[method].mock.calls as unknown as [string, unknown][]) {
        const url = call[0];
        routes.push(`${method} ${url}`);
        const endpoint = contract.paths[`/api/v1${url}`]?.[method];
        expect(endpoint, `${method.toUpperCase()} ${url}`).toBeDefined();
        expect(endpoint.security).toEqual([{ bearerAuth: [] }]);
        expect(endpoint['x-permission']).toContain('flow:');
      }
    }
    expect(new Set(routes).size).toBe(14);
    expect(client.get).toHaveBeenCalledWith('/admin/flow-center/instances/detail', {
      params: { id: '1', taskPage: 2, eventPage: 3 },
    });
  });
});
