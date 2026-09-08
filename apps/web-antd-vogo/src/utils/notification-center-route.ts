import type { RouteLocationNormalized } from 'vue-router';

import type { RouteRecordStringComponent } from '@vben/types';

const legacyPaths: Record<string, string> = {
  '/system/notice': '/notification-center/publish',
  '/sms': '/notification-center/templates/sms',
  '/sms/template': '/notification-center/templates/sms',
  '/sms/variable': '/notification-center/templates/variables',
  '/sms/log': '/notification-center/deliveries/sms',
};

export function notificationLegacyRedirect(
  to: Pick<RouteLocationNormalized, 'hash' | 'path' | 'query'>,
) {
  const path = legacyPaths[to.path];
  return path ? { path, query: to.query, hash: to.hash, replace: true } : undefined;
}

export function withNotificationCenterLanding(
  routes: RouteRecordStringComponent[],
): RouteRecordStringComponent[] {
  return routes.map((route) => {
    if (
      !['NotificationCenter', 'NotificationDeliveryCenter', 'NotificationTemplateCenter'].includes(
        String(route.name),
      )
    )
      return route;
    route = { ...route, children: withNotificationCenterLanding(route.children ?? []) };
    if (route.redirect) return route;
    // Backend menus already contain only routes accessible to this account.
    const landing =
      route.children?.find((child) => child.path === '/notification-center/inbox') ??
      route.children?.find(
        (child) =>
          child.path.startsWith('/notification-center/') &&
          !child.path.includes(':') &&
          !child.meta?.hideInMenu,
      );
    return landing ? { ...route, redirect: landing.path } : route;
  });
}
