import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get } }));

import { getAPIBindingOptionsApi, getAPIGroupsApi, getAPITokensApi, getManagedAPIsApi } from '.';

const lists = [
  ['groups', () => getAPIGroupsApi()],
  ['apis', () => getManagedAPIsApi()],
  ['tokens', () => getAPITokensApi({ keyword: '', page: 1, pageSize: 20 })],
  ['options', () => getAPIBindingOptionsApi('role')],
] as const;

describe('API management list transport', () => {
  beforeEach(() => {
    mocks.get.mockReset();
  });

  it.each(lists)(
    'normalizes legacy null %s lists without dropping pagination',
    async (_name, load) => {
      mocks.get.mockResolvedValue({ items: null, total: 0 });
      expect(await load()).toEqual({ items: [], total: 0 });
    },
  );

  it.each(lists)('preserves populated %s lists and request failures', async (_name, load) => {
    const result = { items: [{ id: '9007199254740999', name: '验收分组' }], total: 1 };
    mocks.get.mockResolvedValue(result);
    expect(await load()).toEqual(result);
    mocks.get.mockRejectedValue(new Error('permission denied'));
    await expect(load()).rejects.toThrow('permission denied');
  });
});
