import type { SiblingOrder } from '#/api/core/sibling-order';

import { computed, ref } from 'vue';

interface Node {
  canReorder?: boolean;
  children?: Node[];
  id: string;
  pid: string;
}

export function hasOrderFilters(value: {
  listSearch: Record<string, unknown>;
  extraFilters: Record<string, unknown>;
}) {
  return [...Object.values(value.listSearch), ...Object.values(value.extraFilters)].some((v) =>
    Array.isArray(v) ? v.length > 0 : v !== undefined && v !== null && v !== '',
  );
}

// 树形列表和扁平列表都按实际父级分组。任一成员不可调整时，整组都不提供移动入口。
function collectGroups(rows: Node[]) {
  const groups = new Map<string, Node[]>();
  function visit(items: Node[]) {
    for (const item of items) {
      const siblings = groups.get(item.pid) ?? [];
      siblings.push(item);
      groups.set(item.pid, siblings);
      if (item.children) visit(item.children);
    }
  }
  visit(rows);
  const index = new Map<string, { ids: string[]; pid: string; index: number }>();
  for (const [pid, items] of groups) {
    if (items.length < 2 || items.length > 1000 || items.some((item) => item.canReorder === false))
      continue;
    const ids = items.map((item) => item.id);
    ids.forEach((id, i) => index.set(id, { pid, ids, index: i }));
  }
  return index;
}

function changeOrder(
  groups: ReturnType<typeof collectGroups>,
  from: string,
  to: string,
): SiblingOrder | undefined {
  const source = groups.get(from);
  const target = groups.get(to);
  if (!source || !target || from === to || source.pid !== target.pid) return undefined;
  const ids = [...source.ids];
  ids.splice(source.index, 1);
  ids.splice(target.index, 0, from);
  return { ids, originalIds: [...source.ids], pid: source.pid };
}

export function useSiblingOrder(
  rows: () => Node[],
  enabled: () => boolean,
  save: (order: SiblingOrder) => Promise<unknown>,
  reload: () => Promise<void>,
) {
  const groups = computed(() =>
    enabled()
      ? collectGroups(rows())
      : new Map<string, { pid: string; ids: string[]; index: number }>(),
  );
  const saving = ref(false);
  const dragged = ref('');
  async function move(from: string, to: string) {
    if (saving.value) return;
    const order = changeOrder(groups.value, from, to);
    if (!order) return;
    saving.value = true;
    try {
      // 服务端校验通过后才重读。失败时保留原顺序，避免回滚覆盖更新的筛选结果。
      await save(order);
      await reload();
    } finally {
      saving.value = false;
    }
  }
  return {
    group: (id: string) => groups.value.get(id),
    busy: () => saving.value,
    start: (id: string) => {
      dragged.value = id;
    },
    stop: () => {
      dragged.value = '';
    },
    accepts: (id: string) =>
      !!dragged.value &&
      dragged.value !== id &&
      groups.value.has(id) &&
      groups.value.get(id)?.pid === groups.value.get(dragged.value)?.pid,
    drop: (id: string) => {
      const source = dragged.value;
      dragged.value = '';
      return move(source, id);
    },
    move,
  };
}
