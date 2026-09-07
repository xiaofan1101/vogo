import type { RoleApi } from '#/api/system/role';

import { describe, expect, it } from 'vitest';

import { changeMenuGrant, grantPages, normalizeDepartments } from '../system/role/permission-draft';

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
  it('does not grant disabled pages through a batch action', () => {
    expect(grantPages([], ['5'], 'all', menus)).toEqual([]);
  });
  it('reduces redundant descendant department selections', () => {
    expect(
      normalizeDepartments(
        ['2', '3'],
        [
          { id: '2', pid: '0', name: 'Parent', assignable: true },
          { id: '3', pid: '2', name: 'Child', assignable: true },
        ],
      ),
    ).toEqual(['2']);
  });
});
