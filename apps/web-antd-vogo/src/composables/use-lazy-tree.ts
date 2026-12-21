import { onBeforeUnmount, shallowRef } from 'vue';

export interface LazyTreeItem {
  hasChildren?: boolean;
  id: string;
}

export interface LazyTreeGroup<T> {
  items: T[];
  page: number;
  total: number;
}

export interface LazyTreePageParams {
  page: number;
  pageSize: number;
  /** 上级 ID；顶层是 LAZY_TREE_ROOT，搜索结果是 LAZY_TREE_SEARCH。 */
  pid: string;
}

export type LazyTreeLoad<T> = (
  params: LazyTreePageParams,
) => Promise<{ items: T[]; total: number }>;

export const LAZY_TREE_ROOT = '0';
/** 搜索结果按一个虚拟上级保存，翻页方式与普通上级相同。 */
export const LAZY_TREE_SEARCH = 'search';

/**
 * 部门这类树按上级分批加载：每个上级的下级分页取，groups 按上级保存已经取到的下级。
 * reset 后，之前发出、还没回来的请求结果全部丢弃。
 */
export function useLazyTree<T extends LazyTreeItem>(load: LazyTreeLoad<T>, pageSize: number) {
  const groups = shallowRef(new Map<string, LazyTreeGroup<T>>());
  const pending = shallowRef(new Set<string>());
  let sequence = 0;

  function children(pid: string): T[] {
    return groups.value.get(pid)?.items ?? [];
  }

  function hasMore(pid: string): boolean {
    const group = groups.value.get(pid);
    return !!group && group.items.length < group.total;
  }

  /** 在已经取到的节点里按 ID 找。 */
  function itemOf(id: string): T | undefined {
    for (const group of groups.value.values()) {
      const item = group.items.find((entry) => entry.id === id);
      if (item) return item;
    }
    return undefined;
  }

  function setPending(pid: string, active: boolean) {
    const next = new Set(pending.value);
    if (active) next.add(pid);
    else next.delete(pid);
    pending.value = next;
  }

  /** 取上级的第一批下级；more 为 true 时接着取下一批。已经取过第一批时不重复请求。 */
  async function loadPage(pid: string, more = false): Promise<void> {
    const current = groups.value.get(pid);
    if (pending.value.has(pid) || (current && !more) || (more && !hasMore(pid))) return;
    const page = more && current ? current.page + 1 : 1;
    const started = sequence;
    setPending(pid, true);
    try {
      const data = await load({ page, pageSize, pid });
      if (started !== sequence) return;
      const items = more && current ? [...current.items, ...data.items] : data.items;
      groups.value = new Map(groups.value).set(pid, { items, page, total: data.total });
    } catch {
      // 请求层已提示；保留未加载状态，重新展开或再点「更多」时可重试。
    } finally {
      if (started === sequence) setPending(pid, false);
    }
  }

  function reset() {
    ++sequence;
    groups.value = new Map();
    pending.value = new Set();
  }

  onBeforeUnmount(() => {
    ++sequence;
  });

  return { children, groups, hasMore, itemOf, loadPage, pending, reset };
}
