import type { RouteRecordStringComponent } from '@vben/types';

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
