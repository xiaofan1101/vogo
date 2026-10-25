import type { MenuApi } from '#/api/system/menu';

export interface PackageMenuNode {
  children?: PackageMenuNode[];
  disableCheckbox: boolean;
  key: number;
  title: string;
}

/** 套餐可选菜单树：平台专属菜单只属于平台租户，显示但不能勾选。 */
export function buildPackageMenuTree(
  list: MenuApi.Item[],
  title: (item: MenuApi.Item) => string,
): PackageMenuNode[] {
  return list.map((item) => ({
    children: item.children?.length ? buildPackageMenuTree(item.children, title) : undefined,
    disableCheckbox: item.platformOnly,
    key: Number(item.id),
    title: title(item),
  }));
}
