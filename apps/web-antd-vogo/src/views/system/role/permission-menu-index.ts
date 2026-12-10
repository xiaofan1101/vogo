import type { RoleApi } from '#/api/system/role';

export interface PermissionMenuNode {
  menu: RoleApi.PermissionMenu;
  children: PermissionMenuNode[];
}

/** Index the immutable catalog once; rendering must not repeatedly scan whole subtrees. */
export function buildPermissionMenuIndex(menus: RoleApi.PermissionMenu[]) {
  const byId = new Map(menus.map((menu) => [menu.id, menu]));
  const modules = menus.filter(
    (menu) => menu.type === 1 && (menu.pid === '0' || !byId.has(menu.pid)),
  );
  const pages = menus.filter((menu) => menu.type === 2);
  const pagesByModule = new Map<string, RoleApi.PermissionMenu[]>();
  const operationsByPage = new Map<string, RoleApi.PermissionMenu[]>();
  for (const menu of menus) {
    if (menu.type !== 2 && menu.type !== 3) continue;
    const visited = new Set<string>([menu.id]);
    let operationIndexed = false;
    let parent = byId.get(menu.pid);
    while (parent && !visited.has(parent.id)) {
      visited.add(parent.id);
      let target: Map<string, RoleApi.PermissionMenu[]> | undefined;
      if (menu.type === 2 && parent.type === 1) target = pagesByModule;
      else if (menu.type === 3 && parent.type === 2 && !operationIndexed) target = operationsByPage;
      if (target) {
        const children = target.get(parent.id) ?? [];
        children.push(menu);
        target.set(parent.id, children);
        // Display actions on their closest page; nested pages have their own panel.
        if (target === operationsByPage) operationIndexed = true;
      }
      parent = byId.get(parent.pid);
    }
  }
  const navigationNodes = new Map<string, PermissionMenuNode>(
    menus
      .filter((menu) => menu.type === 1 || menu.type === 2)
      .map((menu) => [menu.id, { menu, children: [] }]),
  );
  const navigationRoots: PermissionMenuNode[] = [];
  for (const node of navigationNodes.values()) {
    let parent = navigationNodes.get(node.menu.pid);
    const visited = new Set([node.menu.id]);
    for (let ancestor = parent; ancestor; ancestor = navigationNodes.get(ancestor.menu.pid)) {
      if (visited.has(ancestor.menu.id)) {
        parent = undefined;
        break;
      }
      visited.add(ancestor.menu.id);
    }
    if (parent) parent.children.push(node);
    else navigationRoots.push(node);
  }
  const navigationPages: RoleApi.PermissionMenu[] = [];
  const navigationPaths = new Map<string, RoleApi.PermissionMenu[]>();
  const pending = navigationRoots
    .toReversed()
    .map((node) => ({ node, parents: [] as RoleApi.PermissionMenu[] }));
  for (let entry = pending.pop(); entry; entry = pending.pop()) {
    const { node, parents } = entry;
    const path = [...parents, node.menu];
    navigationPaths.set(node.menu.id, path);
    if (node.menu.type === 2) navigationPages.push(node.menu);
    for (const child of node.children.toReversed()) pending.push({ node: child, parents: path });
  }
  return {
    byId,
    modules,
    navigationPages,
    navigationPaths,
    navigationRoots,
    operationsByPage,
    pages,
    pagesByModule,
  };
}
