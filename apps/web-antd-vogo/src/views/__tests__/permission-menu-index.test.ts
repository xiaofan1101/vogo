import type { RoleApi } from '#/api/system/role';

import { describe, expect, it } from 'vitest';

import { descendants } from '../system/role/permission-draft';
import { buildPermissionMenuIndex } from '../system/role/permission-menu-index';

const menu = (id: string, pid: string, type: number) =>
  ({ id, pid, type }) as RoleApi.PermissionMenu;

describe('permission menu index', () => {
  it('preserves catalog order and every nested page action association', () => {
    const menus = [
      menu('write', 'nested', 3),
      menu('root', '0', 1),
      menu('nested', 'page', 2),
      menu('group', 'root', 1),
      menu('page', 'group', 2),
      menu('read', 'page', 3),
      menu('other', 'root', 2),
    ];
    const index = buildPermissionMenuIndex(menus);
    expect(index.modules.map((item) => item.id)).toEqual(['root']);
    expect(index.pagesByModule.get('root')?.map((item) => item.id)).toEqual([
      'nested',
      'page',
      'other',
    ]);
    for (const page of index.pages) {
      const ids = new Set(descendants(page.id, menus));
      expect(index.operationsByPage.get(page.id) ?? []).toEqual(
        menus.filter((item) => item.type === 3 && ids.has(item.id)),
      );
    }
  });

  it('retains orphan roots and terminates invalid ancestor cycles without duplicates', () => {
    const menus = [
      menu('orphan-module', 'missing', 1),
      menu('orphan-page', 'orphan-module', 2),
      menu('a', 'b', 2),
      menu('b', 'a', 2),
      menu('action', 'a', 3),
    ];
    const index = buildPermissionMenuIndex(menus);
    expect(index.modules.map((item) => item.id)).toEqual(['orphan-module']);
    expect(index.pagesByModule.get('orphan-module')?.map((item) => item.id)).toEqual([
      'orphan-page',
    ]);
    expect(index.operationsByPage.get('a')?.map((item) => item.id)).toEqual(['action']);
    expect(index.operationsByPage.get('b')?.map((item) => item.id)).toEqual(['action']);
  });
});
