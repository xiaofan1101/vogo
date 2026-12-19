import { shallowRef, toRaw } from 'vue';

import { cloneDeep } from '@vben/utils';

import { useListSorting } from './use-list-sorting';

interface ListQueryOptions<T> {
  clearSelection?: () => void;
  filters: () => T;
  load: () => Promise<unknown>;
  pagination?: { current: number };
}

/** 输入框保留草稿。请求、翻页和导出只读已提交的条件，分页和当前业务上下文单独传给接口。 */
export function useListQuery<T>(options: ListQueryOptions<T>) {
  const sorting = useListSorting(options.load, options.pagination);
  const snapshot = () => cloneDeep(toRaw(options.filters()));
  const applied = shallowRef<T>(snapshot());

  // 快速翻页时响应可能乱序。只有最后发出的请求可以更新行、总数、导出范围和加载状态。
  function beginRequest() {
    return sorting.start().current;
  }

  function apply() {
    applied.value = snapshot();
    if (options.pagination) options.pagination.current = 1;
    options.clearSelection?.();
  }

  function search() {
    apply();
    return options.load();
  }

  function refresh() {
    options.clearSelection?.();
    return options.load();
  }

  return { applied, apply, beginRequest, refresh, search, sorting };
}
