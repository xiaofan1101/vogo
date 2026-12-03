import type { MenuApi } from '#/api/system/menu';

export interface PackageMenuNode {
  children?: PackageMenuNode[];
  disableCheckbox: boolean;
  key: number;
  title: string;
}

/**
 * 套餐可选菜单树：平台专属菜单只属于平台租户，显示但不能勾选；
 * 租户基础菜单（我的套餐）所有租户都有，固定勾选、不能取消。
 */
export function buildPackageMenuTree(
  list: MenuApi.Item[],
  title: (item: MenuApi.Item) => string,
): PackageMenuNode[] {
  return list.map((item) => ({
    children: item.children?.length ? buildPackageMenuTree(item.children, title) : undefined,
    disableCheckbox: item.platformOnly || item.tenantBaseline,
    key: Number(item.id),
    title: title(item),
  }));
}

/** 租户基础菜单的 ID：套餐编辑时固定显示为已勾选。 */
export function tenantBaselineMenuKeys(list: MenuApi.Item[]): number[] {
  const keys: number[] = [];
  for (const item of list) {
    if (item.tenantBaseline) keys.push(Number(item.id));
    if (item.children?.length) keys.push(...tenantBaselineMenuKeys(item.children));
  }
  return keys;
}
