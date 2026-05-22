import type { Recordable } from "@vben/types";

import { getOfflineIconNames, hasOfflineIconCollection } from "@vben/icons";

/**
 * 一个缓存对象，在不刷新页面时，无需重复请求远程接口
 */
export const ICONS_MAP: Recordable<string[]> = {};

/**
 * 从本地图标集中获取图标数据，避免生产环境运行时访问 Iconify 公网。
 * @param prefix 图标集名称
 * @returns 图标集中包含的所有图标名称
 */
export async function fetchIconsData(prefix: string): Promise<string[]> {
  if (Reflect.has(ICONS_MAP, prefix) && ICONS_MAP[prefix]) {
    return ICONS_MAP[prefix];
  }

  if (hasOfflineIconCollection(prefix)) {
    ICONS_MAP[prefix] = getOfflineIconNames(prefix);
    return ICONS_MAP[prefix];
  }

  ICONS_MAP[prefix] = [];
  return ICONS_MAP[prefix];
}
