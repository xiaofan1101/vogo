import { shallowRef, toRaw } from 'vue';

import { cloneDeep } from '@vben/utils';

interface ListQueryOptions<T> {
  clearSelection?: () => void;
  filters: () => T;
  load: () => Promise<unknown>;
  pagination?: { current: number };
}

/** 输入框保留草稿。请求、翻页和导出只读已提交的条件，分页和当前业务上下文单独传给接口。 */
export function useListQuery<T>(options: ListQueryOptions<T>) {
  const snapshot = () => cloneDeep(toRaw(options.filters()));
  const applied = shallowRef<T>(snapshot());

  // 快速翻页时响应可能乱序。只有最后发出的请求可以更新行、总数、导出范围和加载状态。
  let sequence = 0;
  function beginRequest() {
    const current = ++sequence;
    return () => current === sequence;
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

  return { applied, apply, beginRequest, refresh, search };
}
