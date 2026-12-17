import { reactive } from 'vue';

import { describe, expect, it, vi } from 'vitest';

import { useListQuery } from '../use-list-query';

describe('list queries', () => {
  it('independently invalidates superseded requests without clearing page selections', () => {
    const clearSelection = vi.fn();
    const create = () =>
      useListQuery({ clearSelection, filters: () => ({}), load: async () => {} });
    const left = create();
    const first = left.beginRequest();
    const right = create().beginRequest();
    const second = left.beginRequest();
    expect(first()).toBe(false);
    expect(second()).toBe(true);
    expect(right()).toBe(true);
    expect(clearSelection).not.toHaveBeenCalled();
  });

  it('keeps submitted filters and pagination on refresh, including nested filters', async () => {
    const pagination = reactive({ current: 5, pageSize: 50 });
    const form = reactive({ keyword: '', tags: ['a'] });
    const clearSelection = vi.fn();
    const load = vi.fn(async () => {});
    const query = useListQuery({ clearSelection, filters: () => form, load, pagination });

    form.keyword = 'basic';
    await query.search();
    expect(pagination.current).toBe(1);
    pagination.current = 3;
    form.keyword = 'pending';
    form.tags.push('b');
    await query.refresh();
    expect(query.applied.value).toEqual({ keyword: 'basic', tags: ['a'] });
    expect(pagination).toEqual({ current: 3, pageSize: 50 });
    expect(form.keyword).toBe('pending');
    expect(clearSelection).toHaveBeenCalledTimes(2);
    expect(load).toHaveBeenCalledTimes(2);
  });
});
