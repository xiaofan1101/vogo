import { describe, expect, it } from 'vitest';

import { buildPackageMenuTree, tenantBaselineMenuKeys } from '../tenant/package/menu-tree';

function menu(
  id: string,
  title: string,
  platformOnly: boolean,
  children?: any[],
  tenantBaseline = false,
) {
  return { children, id, platformOnly, tenantBaseline, title } as any;
}

describe('tenant package menu tree', () => {
  it('keeps platform-only menus visible but not selectable', () => {
    const tree = buildPackageMenuTree(
      [
        menu('200', '系统管理', false, [
          menu('201', '用户管理', false),
          menu('209', '定时任务', true, [menu('2090', '查看定时任务', true)]),
        ]),
      ],
      (item) => item.title,
    );
    expect(tree).toEqual([
      {
        children: [
          { children: undefined, disableCheckbox: false, key: 201, title: '用户管理' },
          {
            children: [
              { children: undefined, disableCheckbox: true, key: 2090, title: '查看定时任务' },
            ],
            disableCheckbox: true,
            key: 209,
            title: '定时任务',
          },
        ],
        disableCheckbox: false,
        key: 200,
        title: '系统管理',
      },
    ]);
  });

  it('keeps the tenant baseline subscription menu checked and not removable', () => {
    const list = [
      menu('200', '系统管理', false, [
        menu('201', '用户管理', false),
        menu(
          '216',
          '我的套餐',
          false,
          [menu('2160', '查看套餐与订单', false, undefined, true)],
          true,
        ),
      ]),
    ];
    const tree = buildPackageMenuTree(list, (item) => item.title);
    const system = tree[0]!;
    expect(system.disableCheckbox).toBe(false);
    expect(system.children?.[0]?.disableCheckbox).toBe(false);
    expect(system.children?.[1]?.disableCheckbox).toBe(true);
    expect(system.children?.[1]?.children?.[0]?.disableCheckbox).toBe(true);
    expect(tenantBaselineMenuKeys(list)).toEqual([216, 2160]);
  });
});
