import type { ShallowRef } from 'vue';

import type { ListSorting } from '#/composables/use-list-sorting';

// 只在进入关联记录时保存当前历史条目的已提交筛选和页码。草稿、行数据、任务参数都不进入地址栏或存储。
export function useTaskListReturn<T>(
  list: 'alerts' | 'configuration' | 'executions' | 'jobs',
  applied: ShallowRef<T>,
  pagination: { current: number; pageSize: number },
  apply: () => void,
  sorting?: ListSorting,
) {
  const key = `taskList:${list}`;
  function remember() {
    const { current, pageSize } = pagination;
    history.replaceState(
      {
        ...history.state,
        [key]: { filters: applied.value, current, pageSize, order: sorting?.params },
      },
      '',
    );
  }
  function restore(setFilters: (value: T) => void) {
    const saved = history.state?.[key] as
      | undefined
      | {
          filters: T;
          current: number;
          pageSize: number;
          order?: ListSorting['params'];
        };
    if (!saved) return false;
    history.replaceState({ ...history.state, [key]: undefined }, '');
    setFilters(saved.filters);
    apply();
    if (saved.order?.sortBy)
      sorting?.apply(
        saved.order.sortBy,
        saved.order.sortDirection === 'asc' ? 'ascend' : 'descend',
      );
    pagination.current = saved.current;
    pagination.pageSize = saved.pageSize;
    return true;
  }
  return { remember, restore };
}
