import type { RouteComponent, RouteRecordRaw } from 'vue-router';

import { createMemoryHistory, createRouter } from 'vue-router';

import { describe, expect, it, vi } from 'vitest';

import { accessRoutes, coreRouteNames, protectedRouteNames, routes } from '../routes';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { defaultHomePath: '/analytics' } } }));
// 页面换成带名字的占位组件：路由解析出的懒加载函数取回的是哪个文件，一看名字就知道。
vi.mock('#/views/_core/authentication/forget-password.vue', () => ({
  default: { name: 'ForgetPasswordPage' },
}));
vi.mock('#/views/_core/profile/index.vue', () => ({ default: { name: 'ProfilePage' } }));
vi.mock('#/views/_core/inbox/index.vue', () => ({ default: { name: 'InboxPage' } }));
vi.mock('#/views/dev/gen/index.vue', () => ({ default: { name: 'GenListPage' } }));
vi.mock('#/views/dev/gen/visual.vue', () => ({ default: { name: 'GenVisualPage' } }));

type PageLoader = () => Promise<{ default: { name: string } }>;

function routerOf(records: RouteRecordRaw[]) {
  return createRouter({ history: createMemoryHistory(), routes: records });
}

async function open(records: RouteRecordRaw[], path: string) {
  const resolved = routerOf(records).resolve(path);
  const page = resolved.matched.at(-1)!;
  const load = page.components?.default as PageLoader & RouteComponent;
  const loaded = await load();
  return {
    chain: resolved.matched.map((record) => record.name),
    name: resolved.name,
    page: loaded.default.name,
    params: resolved.params,
  };
}

function routeNames(records: RouteRecordRaw[]): unknown[] {
  return records.flatMap((record) => [record.name, ...routeNames(record.children ?? [])]);
}

describe('route table', () => {
  // 找回密码走后台自己的验证码重置流程，不是框架示例页；未登录也能打开。
  it('serves forget-password from the admin reset page without login', async () => {
    await expect(open(routes, '/auth/forget-password')).resolves.toMatchObject({
      name: 'ForgetPassword',
      page: 'ForgetPasswordPage',
    });
    expect(coreRouteNames).toContain('ForgetPassword');
  });

  // 个人中心、收件箱不在后端菜单里，也要挂在根布局下；它们仍需登录，不算免登录的基本路由。
  it('registers authenticated utility pages independently of backend menus', async () => {
    await expect(open(routes, '/profile')).resolves.toMatchObject({
      chain: ['Root', 'Profile'],
      page: 'ProfilePage',
    });
    await expect(open(routes, '/inbox')).resolves.toMatchObject({
      chain: ['Root', 'Inbox'],
      page: 'InboxPage',
    });
    expect([...protectedRouteNames]).toEqual(expect.arrayContaining(['Profile', 'Inbox']));
    expect(coreRouteNames).not.toContain('Profile');
    expect(coreRouteNames).not.toContain('Inbox');
    expect(routeNames(accessRoutes)).not.toContain('Profile');
    expect(routeNames(accessRoutes)).not.toContain('Inbox');
  });

  it('offers one generator menu and opens the same visual editor for new and saved configurations', async () => {
    await expect(open(accessRoutes, '/dev/gen')).resolves.toMatchObject({
      name: 'CodeGenerator',
      page: 'GenListPage',
    });
    const routes = accessRoutes.find(({ name }) => name === 'DevTools')!.children!;
    expect(routes.filter(({ meta }) => !meta?.hideInMenu).map(({ name }) => name)).toEqual([
      'CodeGenerator',
    ]);
    await expect(open(accessRoutes, '/dev/gen/config/new')).resolves.toMatchObject({
      name: 'GenConfig',
      params: { id: 'new' },
      page: 'GenVisualPage',
    });
    await expect(open(accessRoutes, '/dev/gen/config/42')).resolves.toMatchObject({
      name: 'GenConfig',
      page: 'GenVisualPage',
      params: { id: '42' },
    });
  });
});
