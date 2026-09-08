import type { RoleApi } from '#/api/system/role';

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
    let parent = byId.get(menu.pid);
    while (parent && !visited.has(parent.id)) {
      visited.add(parent.id);
      const target =
        menu.type === 2 && parent.type === 1
          ? pagesByModule
          : menu.type === 3 && parent.type === 2
            ? operationsByPage
            : undefined;
      if (target) {
        const children = target.get(parent.id) ?? [];
        children.push(menu);
        target.set(parent.id, children);
      }
      parent = byId.get(parent.pid);
    }
  }
  return { modules, operationsByPage, pages, pagesByModule };
}
