import type { MenuApi } from '#/api/system/menu';

import { describe, expect, it } from 'vitest';

import { useSiblingOrder } from '#/composables/use-sibling-order';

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

describe('sibling order', () => {
  it('moves only within the same complete group, with the original ids and a server reload', async () => {
    const calls: unknown[] = [];
    const order = useSiblingOrder(
      () => tree,
      () => true,
      async (request) => calls.push(request),
      async () => {
        calls.push('reload');
      },
    );
    await order.move('13', '11');
    await order.move('11', '13');
    await order.move('11', '2');
    await order.move('11', '11');
    expect(calls).toEqual([
      { pid: '1', originalIds: ['11', '12', '13'], ids: ['13', '11', '12'] },
      'reload',
      { pid: '1', originalIds: ['11', '12', '13'], ids: ['12', '13', '11'] },
      'reload',
    ]);
  });
  it('blocks restricted groups, hidden handles and failed writes without changing the rendered order', async () => {
    const rows = [
      { pid: '1', id: '1' },
      { pid: '1', id: '2' },
    ];
    const fail = async () => {
      throw new Error('conflict');
    };
    const reload = async () => {
      throw new Error('unexpected reload');
    };
    const restricted = useSiblingOrder(
      () => [...rows, { pid: '1', id: '3', canReorder: false }],
      () => true,
      fail,
      reload,
    );
    expect(restricted.group('1')).toBeUndefined();
    expect(
      useSiblingOrder(
        () => rows,
        () => false,
        fail,
        reload,
      ).group('1'),
    ).toBeUndefined();
    const order = useSiblingOrder(
      () => rows,
      () => true,
      fail,
      reload,
    );
    await expect(order.move('1', '2')).rejects.toThrow('conflict');
    expect(order.group('2')?.ids).toEqual(['1', '2']);
    expect(order.busy()).toBe(false);
  });
});
