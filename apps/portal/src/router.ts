import type { Router, RouteRecordRaw, RouterHistory } from 'vue-router';

import { createRouter, createWebHistory } from 'vue-router';

const MemberPage = () => import('./pages/MemberPage.vue');
const LegalPage = () => import('./pages/LegalPage.vue');

export const routes: RouteRecordRaw[] = [
  { component: () => import('./pages/HomePage.vue'), name: 'home', path: '/' },
  { component: () => import('./pages/NewsListPage.vue'), name: 'news', path: '/news' },
  {
    component: () => import('./pages/NewsDetailPage.vue'),
    name: 'news-detail',
    path: '/news/:slug',
  },
  { component: () => import('./pages/DocsPage.vue'), name: 'docs', path: '/docs' },
  { component: () => import('./pages/DocsPage.vue'), name: 'docs-detail', path: '/docs/:slug' },
  { component: MemberPage, name: 'member', path: '/member' },
  // 用户协议和隐私政策，页脚始终链接到这两页，注册时的同意选项也链接到这里。
  { component: LegalPage, name: 'legal-terms', path: '/legal/terms', props: { kind: 'terms' } },
  {
    component: LegalPage,
    name: 'legal-privacy',
    path: '/legal/privacy',
    props: { kind: 'privacy' },
  },
  // 会员第三方授权固定回跳此路径（tenant_member_oauth_flow.return_path 默认值）。
  { component: MemberPage, name: 'member-callback', path: '/auth/member/callback' },
  // 兜底：其余路径显示 404 视图（在当前模板的布局里，页面设置 noindex）。必须放在最后。
  {
    component: () => import('./pages/NotFoundPage.vue'),
    name: 'not-found',
    path: '/:pathMatch(.*)*',
  },
];

/** 服务端对非 /api/、/admin/ 路径回退到门户 index.html，因此使用 history 路由。 */
export function createPortalRouter(history: RouterHistory = createWebHistory()): Router {
  return createRouter({
    history,
    routes,
    scrollBehavior: (to) => (to.hash ? { behavior: 'smooth', el: to.hash } : { top: 0 }),
  });
}
