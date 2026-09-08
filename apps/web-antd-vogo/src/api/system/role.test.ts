import { beforeEach, describe, expect, it, vi } from 'vitest';

import { getRoleWorkspaceApi } from './role';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get } }));

const workspace = {
  role: { id: '9007199254740999', code: 'operator', apiPermissions: ['config:read'] },
  canGrantAllData: false,
  version: 'v1',
  catalogVersion: 'catalog-v1',
  menuIds: [],
  menus: [],
  departments: [],
  fields: [],
  apis: [],
};
beforeEach(() => {
  mocks.get.mockReset();
});
describe('role workspace transport', () => {
  it.each(['menuIds', 'menus', 'departments', 'fields', 'apis'])(
    'normalizes an empty legacy %s catalog',
    async (key) => {
      mocks.get.mockResolvedValue({ ...workspace, [key]: null });
      expect(await getRoleWorkspaceApi(workspace.role.id)).toEqual(workspace);
      expect(mocks.get).toHaveBeenCalledWith('/admin/role/workspace', {
        params: { id: workspace.role.id },
      });
    },
  );
  it('preserves existing grants, catalog data and request failures', async () => {
    const data = {
      ...workspace,
      apis: [{ code: 'config:read', enabled: false, registered: true }],
    };
    mocks.get.mockResolvedValue(data);
    expect(await getRoleWorkspaceApi()).toEqual(data);
    mocks.get.mockRejectedValue(new Error('permission denied'));
    await expect(getRoleWorkspaceApi()).rejects.toThrow('permission denied');
  });
});
