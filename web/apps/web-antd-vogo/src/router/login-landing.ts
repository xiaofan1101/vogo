import type { Router, RouteRecordRaw } from 'vue-router';

import type { MenuRecordRaw } from '@vben/types';

import { protectedRouteNames } from '#/router/routes';

function containsRoute(routes: RouteRecordRaw[], name: RouteRecordRaw['name']): boolean {
  return routes.some((route) => route.name === name || containsRoute(route.children ?? [], name));
}

function canOpenPage(router: Router, path: string, routes: RouteRecordRaw[], depth = 0): boolean {
  if (!path.startsWith('/') || path.startsWith('//') || depth > 8) return false;
  const resolved = router.resolve(path);
  const page = resolved.matched.at(-1);
  if (
    !page ||
    page.name === 'FallbackNotFound' ||
    page.name === 'Login' ||
    (!protectedRouteNames.has(page.name) && !containsRoute(routes, page.name)) ||
    resolved.matched.some((record) => record.meta.menuVisibleWithForbidden)
  )
    return false;
  if (page.redirect) {
    if (typeof page.redirect === 'function') return false;
    return canOpenPage(router, router.resolve(page.redirect).fullPath, routes, depth + 1);
  }
  return !!page.components?.default;
}

function firstAccessibleMenu(
  router: Router,
  menus: MenuRecordRaw[],
  routes: RouteRecordRaw[],
): string | undefined {
  for (const menu of menus) {
    if (menu.disabled || menu.show === false) continue;
    const child = firstAccessibleMenu(router, menu.children ?? [], routes);
    if (child) return child;
    if (canOpenPage(router, menu.path, routes)) return menu.path;
  }
  return undefined;
}

function resolveAccessibleHomePath(
  router: Router,
  menus: MenuRecordRaw[],
  routes: RouteRecordRaw[],
  preferredPath: string | undefined,
  defaultPath: string,
): string {
  for (const path of [preferredPath, defaultPath]) {
    if (path && canOpenPage(router, path, routes)) return path;
  }
  // Profile is an existing authenticated route and needs no business-menu grant.
  return firstAccessibleMenu(router, menus, routes) ?? '/profile';
}

// 登录跳转目标只接受本应用内的绝对路径：以单个 / 开头，不能是 //host 或 /\host 这类会被当成外站的写法。
function decodeInAppPath(redirect: unknown): string | undefined {
  if (typeof redirect !== 'string') return undefined;
  try {
    const path = decodeURIComponent(redirect);
    return /^\/(?![/\\])/.test(path) ? path : undefined;
  } catch {
    return undefined;
  }
}

function resolveLoginRedirect(
  router: Router,
  redirect: unknown,
  homePath: string,
  routes: RouteRecordRaw[],
): string {
  const path = decodeInAppPath(redirect);
  return path && canOpenPage(router, path, routes) ? path : homePath;
}

export { canOpenPage, decodeInAppPath, resolveAccessibleHomePath, resolveLoginRedirect };
