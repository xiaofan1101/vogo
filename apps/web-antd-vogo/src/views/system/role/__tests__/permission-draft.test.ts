import type { RoleApi } from '#/api/system/role';

import { describe, expect, it } from 'vitest';

import {
  changeMenuGrant,
  copyDraftFromWorkspace,
  grantPages,
  normalizeDepartments,
} from '../permission-draft';

const menus = [
  { id: '1', pid: '0', type: 1, assignable: true },
  { id: '2', pid: '1', type: 2, assignable: true },
  { id: '3', pid: '2', type: 3, assignable: true, readOnly: true },
  { id: '4', pid: '2', type: 3, assignable: true, readOnly: false },
  { id: '5', pid: '1', type: 2, assignable: false },
] as RoleApi.PermissionMenu[];

describe('role permission drafts', () => {
  it('includes ancestors and removes operations when revoking their page', () => {
    expect(changeMenuGrant([], '4', true, menus)).toEqual(['1', '2', '4']);
    expect(changeMenuGrant(['1', '2', '3', '4'], '2', false, menus)).toEqual(['1']);
  });
  it('grant read preserves writes and never includes unregistered operations', () => {
    expect(grantPages(['4'], ['2'], 'read', menus)).toEqual(['1', '2', '3', '4']);
    expect(grantPages([], ['2'], 'read', menus)).toEqual(['1', '2', '3']);
  });
  it('grants back a menu the role already had even when the operator cannot grant it', () => {
    // 角色原有页面 5（不可授出）：操作人取消后可以再勾回来；角色原来没有时仍然不能勾。
    expect(changeMenuGrant(['1'], '5', true, menus, ['1', '5'])).toEqual(['1', '5']);
    expect(changeMenuGrant(['1'], '5', true, menus)).toEqual(['1']);
  });
  it('does not grant disabled pages through a batch action', () => {
    expect(grantPages([], ['5'], 'all', menus)).toEqual([]);
  });
  it('reduces redundant descendant department selections', () => {
    expect(
      normalizeDepartments(
        ['2', '3', '4'],
        new Map([
          ['2', { ancestors: [], name: 'Parent' }],
          ['3', { ancestors: ['2'], name: 'Child' }],
          ['4', { ancestors: ['2', '3'], name: 'Grandchild' }],
        ]),
      ),
    ).toEqual(['2']);
  });
  it('copies permissions into a new, enabled, permanent role', () => {
    const source = {
      menuIds: ['1', '2'],
      role: {
        apiPermissions: ['api:a'],
        code: 'auditor',
        dataScope: 2,
        deptIds: ['9'],
        fieldPermissions: ['system:user.email:hidden'],
        isBuiltin: true,
        name: '审计员',
        remark: 'note',
        sort: 3,
        status: 2,
        validUntil: '2026-12-31 00:00:00',
      },
    } as RoleApi.Workspace;

    expect(copyDraftFromWorkspace(source, ' 副本')).toEqual({
      apiPermissions: ['api:a'],
      code: 'auditor_copy',
      dataScope: 2,
      deptIds: ['9'],
      fieldPermissions: ['system:user.email:hidden'],
      menuIds: ['1', '2'],
      name: '审计员 副本',
      remark: 'note',
      sort: undefined,
      status: 1,
      validFrom: undefined,
      validUntil: undefined,
    });
  });
});
