import type { RoleApi } from '#/api/system/role';

import { describe, expect, it } from 'vitest';

import { buildPermissionMenuIndex } from '../system/role/permission-menu-index';

const menu = (id: string, pid: string, type: number) =>
  ({ id, pid, type }) as RoleApi.PermissionMenu;

describe('permission menu index', () => {
  it('builds menu navigation with nested directories and pages in catalog sibling order', () => {
    const menus = [
      menu('second-root', '0', 1),
      menu('root', '0', 1),
      menu('group', 'root', 1),
      menu('page', 'group', 2),
      menu('nested', 'page', 2),
      menu('action', 'nested', 3),
      menu('other', 'root', 2),
      menu('standalone', '0', 2),
    ];
    const index = buildPermissionMenuIndex(menus);
    expect(index.navigationRoots.map((node) => node.menu.id)).toEqual([
      'second-root',
      'root',
      'standalone',
    ]);
    expect(index.navigationPages.map((item) => item.id)).toEqual([
      'page',
      'nested',
      'other',
      'standalone',
    ]);
    expect(index.navigationPaths.get('nested')?.map((item) => item.id)).toEqual([
      'root',
      'group',
      'page',
      'nested',
    ]);
    expect(index.navigationPaths.has('action')).toBe(false);
  });

  it('preserves catalog order and associates each action with its closest page', () => {
    const menus = [
      menu('write', 'action-group', 3),
      menu('action-group', 'nested', 3),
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
    expect(index.operationsByPage.get('page')?.map((item) => item.id)).toEqual(['read']);
    expect(index.operationsByPage.get('nested')?.map((item) => item.id)).toEqual([
      'write',
      'action-group',
    ]);
    expect(index.operationsByPage.has('other')).toBe(false);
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
    expect(index.operationsByPage.has('b')).toBe(false);
    expect(index.navigationPages.map((item) => item.id)).toEqual(['orphan-page', 'a', 'b']);
  });
});
