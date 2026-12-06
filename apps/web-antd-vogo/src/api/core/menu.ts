import type { RouteRecordStringComponent } from '@vben/types';

import { requestClient } from '#/api/request';

/**
 * 获取用户所有菜单
 */
export async function getAllMenusApi(locale?: string) {
  // 菜单标题由后端按请求语言翻译；切换语言时按目标语言取，不用当前语言。
  return requestClient.get<RouteRecordStringComponent[]>(
    '/admin/menu/all',
    locale ? { headers: { 'Accept-Language': locale } } : undefined,
  );
}
