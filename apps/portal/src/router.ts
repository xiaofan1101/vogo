import type { Router, RouteRecordRaw, RouterHistory } from 'vue-router';

import { createRouter, createWebHistory } from 'vue-router';

export const routes: RouteRecordRaw[] = [
  { component: () => import('./pages/HomePage.vue'), name: 'home', path: '/' },
];

/** 服务端对非 /api/、/admin/ 路径回退到门户 index.html，因此使用 history 路由。 */
export function createPortalRouter(history: RouterHistory = createWebHistory()): Router {
  return createRouter({
    history,
    routes,
    scrollBehavior: (to) => (to.hash ? { behavior: 'smooth', el: to.hash } : { top: 0 }),
  });
}
