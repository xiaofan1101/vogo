import { setCurrentTimezone } from '@vben/utils';

import dayjs from 'dayjs';
import { afterEach, describe, expect, it } from 'vitest';

import {
  buildListFilterParams,
  filterListTree,
  getFilterDateRange,
  getInclusiveFilterRange,
  resetListFilters,
  setFilterDateRange,
} from '../list-filters';

afterEach(() => {
  setCurrentTimezone();
});

describe('list filters', () => {
  it('keeps the ancestor path to a matching child without changing the source tree', () => {
    const nodes = [
      { name: 'parent', children: [{ name: 'match' }, { name: 'other' }] },
      { name: 'unrelated' },
    ];
    expect(filterListTree(nodes, (node) => node.name === 'match')).toEqual([
      { name: 'parent', children: [{ name: 'match', children: undefined }] },
    ]);
    expect(nodes[0]!.children).toHaveLength(2);
  });
  it('omits empty conditions, trims text, and preserves zero and false', () => {
    expect(
      buildListFilterParams({
        name: ' admin ',
        blank: ' ',
        status: 0,
        locked: false,
        missing: undefined,
      }),
    ).toEqual({ name: 'admin', status: 0, locked: false });
  });

  it('preserves hours, minutes and seconds with an exclusive end-second boundary', () => {
    const filters = {};
    const range: [string, string] = ['2026-09-07 10:15:32', '2026-09-07 14:30:47'];
    setFilterDateRange(filters, 'createdFrom', 'createdTo', range);
    expect(filters).toEqual({
      createdFrom: dayjs(range[0]).toISOString(),
      createdTo: dayjs('2026-09-07 14:30:48').toISOString(),
    });
    expect(getFilterDateRange(filters, 'createdFrom', 'createdTo')).toEqual(range);
    setFilterDateRange(filters, 'createdFrom', 'createdTo', null);
    expect(buildListFilterParams(filters)).toEqual({});
    expect(getFilterDateRange(filters, 'createdFrom', 'createdTo')).toBeUndefined();
  });

  it('can query one second and carry the end boundary across midnight', () => {
    const filters = {};
    const range: [string, string] = ['2026-12-31 23:59:59', '2026-12-31 23:59:59'];
    setFilterDateRange(filters, 'createdFrom', 'createdTo', range);
    expect(filters).toEqual({
      createdFrom: dayjs(range[0]).toISOString(),
      createdTo: dayjs('2027-01-01 00:00:00').toISOString(),
    });
    expect(getFilterDateRange(filters, 'createdFrom', 'createdTo')).toEqual(range);
  });

  it('keeps the full end second for inclusive log APIs without shifting timezones', () => {
    expect(
      getInclusiveFilterRange(['2026-09-07T10:15:32+08:00', '2026-09-07T10:15:32+08:00']),
    ).toEqual(['2026-09-07T02:15:32.000Z', '2026-09-07T02:15:32.999999Z']);
    expect(
      getInclusiveFilterRange(['2026-12-31T23:59:59-05:00', '2026-12-31T23:59:59-05:00']),
    ).toEqual(['2027-01-01T04:59:59.000Z', '2027-01-01T04:59:59.999999Z']);
    expect(getInclusiveFilterRange(undefined)).toBeUndefined();
  });

  it('reads picked times in the interface time zone and shows them back the same', () => {
    // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
    setCurrentTimezone('Pacific/Kiritimati');
    const filters = {};
    const range: [string, string] = ['2026-09-08 00:00:00', '2026-09-08 23:59:59'];

    setFilterDateRange(filters, 'createdFrom', 'createdTo', range);

    expect(filters).toEqual({
      createdFrom: '2026-09-07T10:00:00.000Z',
      createdTo: '2026-09-08T10:00:00.000Z',
    });
    expect(getFilterDateRange(filters, 'createdFrom', 'createdTo')).toEqual(range);
    expect(getInclusiveFilterRange(range)).toEqual([
      '2026-09-07T10:00:00.000Z',
      '2026-09-08T09:59:59.999999Z',
    ]);
    // 带偏移的时间已指明时刻，不受界面时区影响。
    expect(
      getInclusiveFilterRange(['2026-09-07T10:15:32+08:00', '2026-09-07T10:15:32+08:00']),
    ).toEqual(['2026-09-07T02:15:32.000Z', '2026-09-07T02:15:32.999999Z']);
  });

  it('clears every advanced condition in place when resetting', () => {
    const filters = { phone: '123', roleId: '9007199254740993', status: 0 };
    const original = filters;
    resetListFilters(filters);
    expect(filters).toBe(original);
    expect(buildListFilterParams(filters)).toEqual({});
  });
});
