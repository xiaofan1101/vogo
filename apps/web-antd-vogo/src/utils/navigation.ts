import type { RouteRecordStringComponent } from '@vben/types';

import { $t } from '#/locales';
import builtInNavigation from '#/locales/langs/en-US/navigation.json';

interface MenuTitleSource {
  name?: null | string;
  title?: null | string;
}

const builtInMenuNames = new Set<string>(Object.keys(builtInNavigation));

function getBuiltInMenuLocaleKey(name: unknown) {
  if (typeof name !== 'string' || !builtInMenuNames.has(name)) return undefined;
  return `navigation.${name}`;
}

function localizeBuiltInMenuTitle(menu: MenuTitleSource) {
  const key = getBuiltInMenuLocaleKey(menu.name);
  if (key) return $t(key);
  return menu.title ?? menu.name ?? '';
}

function localizeBuiltInMenuRoutes(
  routes: RouteRecordStringComponent[],
): RouteRecordStringComponent[] {
  return routes.map((route) => {
    const key = getBuiltInMenuLocaleKey(route.name);
    return {
      ...route,
      children: route.children ? localizeBuiltInMenuRoutes(route.children) : route.children,
      meta: route.meta && key ? { ...route.meta, title: key } : route.meta,
    };
  });
}

export { getBuiltInMenuLocaleKey, localizeBuiltInMenuRoutes, localizeBuiltInMenuTitle };
