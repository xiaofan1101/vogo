import type { ListOrder } from '#/api/core/list';

import { shallowRef } from 'vue';

import catalog from '../../../../../server/internal/library/listfilter/catalog.json';

export type SortResource = keyof typeof catalog;
export type ListSorting = ReturnType<typeof useListSorting>;
interface Page {
  current: number;
  pageSize?: number;
}

export function sortableFields(resource?: SortResource): readonly string[] {
  const definition = resource && catalog[resource];
  return definition && 'sortable' in definition ? definition.sortable : [];
}

// 只在本次请求成功时保存表头和页码。快速切换时，旧请求失败也不能回滚新结果。
export function useListSorting(load: () => Promise<unknown>, page?: Page) {
  const pending = shallowRef<ListOrder>({});
  let saved: ListOrder = {};
  let savedPage = page?.current ?? 1;
  let savedSize = page?.pageSize;
  let version = 0;
  function start() {
    const request = ++version;
    let accepted = false;
    return {
      accept() {
        if (request !== version) return false;
        accepted = true;
        saved = pending.value;
        savedPage = page?.current ?? 1;
        savedSize = page?.pageSize;
        return true;
      },
      finish() {
        if (request !== version) return false;
        if (!accepted) {
          pending.value = saved;
          if (page) {
            page.current = savedPage;
            if (savedSize !== undefined) page.pageSize = savedSize;
          }
        }
        return true;
      },
      current: () => request === version,
    };
  }
  function reset(scopeChanged = false) {
    version++;
    pending.value = {};
    if (scopeChanged) {
      saved = {};
      savedPage = 1;
      savedSize = page?.pageSize;
    }
    if (page) page.current = 1;
  }
  function apply(key: string, order?: null | string) {
    pending.value = order
      ? { sortBy: key, sortDirection: order === 'ascend' ? 'asc' : 'desc' }
      : {};
    if (page) page.current = 1;
  }
  return {
    apply,
    get params() {
      return pending.value;
    },
    change(key: string, order?: null | string) {
      apply(key, order);
      return load();
    },
    reset,
    start,
  };
}
