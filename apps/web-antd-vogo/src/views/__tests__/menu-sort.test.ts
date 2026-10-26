import type { MenuApi } from '#/api/system/menu';

import { describe, expect, it } from 'vitest';

import { moveMenu } from '../system/menu/menu-sort';

const tree = [
  {
    children: [
      { id: '11', pid: '1' },
      { id: '12', pid: '1' },
      { id: '13', pid: '1' },
    ],
    id: '1',
    pid: '0',
  },
  { id: '2', pid: '0' },
] as MenuApi.Item[];

describe('menu drag sorting', () => {
  it('moves a menu to the position of the sibling it is dropped on', () => {
    expect(moveMenu(tree, '13', '11')).toEqual({ ids: ['13', '11', '12'], pid: '1' });
    expect(moveMenu(tree, '11', '13')).toEqual({ ids: ['12', '13', '11'], pid: '1' });
    expect(moveMenu(tree, '2', '1')).toEqual({ ids: ['2', '1'], pid: '0' });
  });

  it('ignores drops outside the same parent or onto itself', () => {
    expect(moveMenu(tree, '11', '2')).toBeUndefined();
    expect(moveMenu(tree, '12', '12')).toBeUndefined();
  });
});
