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

it('sorts the submitted filters once, keeps selections and restores the last successful page after a failure', async () => {
  const pagination = reactive({ current: 3, pageSize: 20 });
  const clearSelection = vi.fn();
  const draft = reactive({ name: 'submitted' });
  const load = vi.fn(async () => {});
  const query = useListQuery({ filters: () => draft, pagination, load, clearSelection });
  const { sorting } = query;
  const initial = sorting.start();
  expect(initial.accept()).toBe(true);
  initial.finish();
  draft.name = 'draft';
  await sorting.change('username', 'ascend');
  const old = sorting.start();
  expect(query.applied.value.name).toBe('submitted');
  expect(pagination).toEqual({ current: 1, pageSize: 20 });
  expect(clearSelection).not.toHaveBeenCalled();
  expect(load).toHaveBeenCalledTimes(1);
  await sorting.change('username', 'descend');
  const current = sorting.start();
  expect(old.accept()).toBe(false);
  expect(old.finish()).toBe(false);
  expect(current.finish()).toBe(true);
  expect(pagination.current).toBe(3);
  expect(sorting.params).toEqual({});
  await sorting.change('username', 'ascend');
  const success = sorting.start();
  success.accept();
  success.finish();
  await query.search();
  expect(sorting.params).toEqual({ sortBy: 'username', sortDirection: 'asc' });
  expect(query.applied.value.name).toBe('draft');
  expect(clearSelection).toHaveBeenCalledTimes(1);
  pagination.current = 4;
  await query.refresh();
  expect(sorting.params.sortDirection).toBe('asc');
  expect(pagination.current).toBe(4);
  const previous = sorting.start();
  sorting.reset(true);
  expect(previous.accept()).toBe(false);
  expect(sorting.params).toEqual({});
  expect(pagination.current).toBe(1);
});
