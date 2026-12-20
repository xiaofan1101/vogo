import type { Ref } from 'vue';

import { computed, onBeforeUnmount, ref } from 'vue';

interface TreeRecord {
  hasChildren?: boolean;
  id: string;
  treePath?: string;
}

// 下划线前缀避开数据库列转出的业务属性（业务表允许有 children 列）。
export type TreeRow<T> = T & { __children?: TreeRow<T>[]; __nextPage?: number };

export function useGeneratedTree<T extends TreeRecord>(
  load: (params: {
    page: number;
    pageSize: number;
    pid: string;
  }) => Promise<{ items: T[]; total: number }>,
) {
  const rows = ref([]) as Ref<TreeRow<T>[]>;
  const flatRows = computed(() => {
    function walk(items: TreeRow<T>[]): T[] {
      return items.flatMap((item) => [item, ...walk(item.__children ?? [])]);
    }
    return walk(rows.value);
  });
  const expanded = ref<string[]>([]);
  const loading = ref(new Set<string>());
  let sequence = 0;

  function mapRows(items: T[], searching = false): TreeRow<T>[] {
    return items.map((item) =>
      item.hasChildren && !searching ? { ...item, __children: [] } : item,
    );
  }

  function reset(items: T[], searching: boolean) {
    ++sequence;
    expanded.value = [];
    loading.value.clear();
    rows.value = mapRows(items, searching);
  }

  async function more(row: TreeRow<T>) {
    const current = sequence;
    if (loading.value.has(row.id)) return;
    const page = row.__nextPage ?? 1;
    loading.value.add(row.id);
    try {
      const { items, total } = await load({ pid: row.id, page, pageSize: 100 });
      if (current !== sequence) return;
      row.__children = [...(row.__children ?? []), ...mapRows(items)];
      row.__nextPage = page * 100 < total ? page + 1 : undefined;
      if (row.__children.length === 0) row.__children = undefined;
    } catch {
      // 失败后允许重新展开；翻下一页失败时保留已加载行。
      if (current === sequence && page === 1)
        expanded.value = expanded.value.filter((id) => id !== row.id);
    } finally {
      if (current === sequence) loading.value.delete(row.id);
    }
  }

  function expand(open: boolean, row: TreeRow<T>) {
    expanded.value = expanded.value.filter((id) => id !== row.id);
    if (!open) return;
    expanded.value.push(row.id);
    if (!row.__children?.length) void more(row);
  }

  onBeforeUnmount(() => {
    ++sequence;
  });
  return { expand, expanded, flatRows, loading, more, reset, rows };
}
