import type { Router, RouteRecordRaw } from 'vue-router';

import type { RouteRecordStringComponent } from '@vben/types';

import { useAccessStore, useTabbarStore } from '@vben/stores';
import { generateMenus } from '@vben/utils';

import { getAllMenusApi } from '#/api';

/** 路由名 → 菜单标题。内置菜单的标题由后端按请求语言翻译好返回，换语言时要重新取。 */
export type MenuTitles = Map<string, string>;

export interface MenuTitleSource {
  /** 把标题写到路由、侧边栏菜单和已打开的标签页上。 */
  apply(titles: MenuTitles): void;
  /** 按指定语言取后端菜单的标题；还没生成菜单（没登录、正在登录）或请求失败时返回 null，不影响切换语言。 */
  load(locale: string): Promise<MenuTitles | null>;
  /** 这些路由现在显示的标题，切换语言失败回滚时用。 */
  snapshot(names: Iterable<string>): MenuTitles;
}

/** 后端菜单树里每个路由名对应的标题。 */
export function collectMenuTitles(menus: RouteRecordStringComponent[]): MenuTitles {
  const titles: MenuTitles = new Map();
  const walk = (items: RouteRecordStringComponent[]) => {
    for (const item of items) {
      const title = item.meta?.title;
      if (typeof item.name === 'string' && typeof title === 'string') titles.set(item.name, title);
      if (item.children) walk(item.children);
    }
  };
  walk(menus);
  return titles;
}

function renameRoutes(routes: RouteRecordRaw[], titles: MenuTitles) {
  for (const route of routes) {
    const title = typeof route.name === 'string' ? titles.get(route.name) : undefined;
    if (title !== undefined && route.meta) route.meta.title = title;
    if (route.children) renameRoutes(route.children, titles);
  }
}

export function createMenuTitleSource(router: Router): MenuTitleSource {
  return {
    apply(titles) {
      for (const record of router.getRoutes()) {
        const title = typeof record.name === 'string' ? titles.get(record.name) : undefined;
        if (title !== undefined) record.meta.title = title;
      }
      // 当前页面的 meta 是导航时从路由复制出来的，页面标题读它，要单独改。
      const current = router.currentRoute.value;
      const currentTitle = typeof current.name === 'string' ? titles.get(current.name) : undefined;
      if (currentTitle !== undefined) current.meta.title = currentTitle;
      const accessStore = useAccessStore();
      renameRoutes(accessStore.accessRoutes, titles);
      accessStore.setAccessMenus(generateMenus(accessStore.accessRoutes, router));
      for (const tab of useTabbarStore().tabs) {
        const title = typeof tab.name === 'string' ? titles.get(tab.name) : undefined;
        if (title !== undefined) tab.meta.title = title;
      }
    },
    async load(locale) {
      if (!useAccessStore().isAccessChecked) return null;
      try {
        return collectMenuTitles(await getAllMenusApi(locale));
      } catch {
        // 请求层已经提示了失败原因；菜单标题保持原来的语言，界面其他部分照常切换。
        return null;
      }
    },
    snapshot(names) {
      const current: MenuTitles = new Map();
      const wanted = new Set(names);
      for (const record of router.getRoutes()) {
        const title = record.meta.title;
        if (
          typeof record.name === 'string' &&
          wanted.has(record.name) &&
          typeof title === 'string'
        ) {
          current.set(record.name, title);
        }
      }
      return current;
    },
  };
}
