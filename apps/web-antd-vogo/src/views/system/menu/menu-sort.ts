import type { MenuApi } from '#/api/system/menu';

export interface MenuOrder {
  ids: string[];
  pid: string;
}

function findSiblings(items: MenuApi.Item[], id: string): MenuApi.Item[] | undefined {
  if (items.some((item) => item.id === id)) return items;
  for (const item of items) {
    const found = item.children?.length ? findSiblings(item.children, id) : undefined;
    if (found) return found;
  }
  return undefined;
}

/** 把拖动的菜单移到放下处同级菜单的位置；只在同一父级内调整，返回该父级的完整新顺序。 */
export function moveMenu(
  tree: MenuApi.Item[],
  draggedId: string,
  targetId: string,
): MenuOrder | undefined {
  if (draggedId === targetId) return undefined;
  const siblings = findSiblings(tree, draggedId);
  if (!siblings?.some((item) => item.id === targetId)) return undefined;
  const ids = siblings.map((item) => item.id).filter((id) => id !== draggedId);
  const from = siblings.findIndex((item) => item.id === draggedId);
  const to = siblings.findIndex((item) => item.id === targetId);
  // 向下拖放到目标之后，向上拖放到目标之前。
  const insertAt = ids.indexOf(targetId) + (from < to ? 1 : 0);
  return {
    ids: [...ids.slice(0, insertAt), draggedId, ...ids.slice(insertAt)],
    pid: siblings[0]?.pid ?? '0',
  };
}
