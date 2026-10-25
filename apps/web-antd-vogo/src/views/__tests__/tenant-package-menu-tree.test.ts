import { describe, expect, it } from 'vitest';

import { buildPackageMenuTree } from '../tenant/package/menu-tree';

function menu(id: string, title: string, platformOnly: boolean, children?: any[]) {
  return { children, id, platformOnly, title } as any;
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
});
