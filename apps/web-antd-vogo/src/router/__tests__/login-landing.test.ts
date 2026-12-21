import type { RouteRecordRaw } from 'vue-router';

import type { MenuRecordRaw } from '@vben/types';

import { createMemoryHistory, createRouter } from 'vue-router';

import { beforeEach, describe, expect, it, vi } from 'vitest';

import { createRouterGuard } from '../guard';

const state = vi.hoisted(() => ({
  access: {
    browserSession: '',
    accessCodes: [] as string[],
    setAccessCodes(codes: string[]) {
      this.accessCodes = codes;
    },
    isAccessChecked: false,
    accessMenus: [] as MenuRecordRaw[],
    accessRoutes: [] as RouteRecordRaw[],
    setAccessMenus(menus: MenuRecordRaw[]) {
      this.accessMenus = menus;
    },
    setAccessRoutes(routes: RouteRecordRaw[]) {
      this.accessRoutes = routes;
    },
    setIsAccessChecked(value: boolean) {
      this.isAccessChecked = value;
    },
  },
  user: {
    userInfo: { roles: ['qa_flow'], homePath: '/analytics', mustChangePassword: false },
    setUserInfo(info: { homePath: string; mustChangePassword: boolean; roles: string[] }) {
      this.userInfo = info;
    },
  },
  events: [] as string[],
  invalidateAt: '',
  loadCodes: vi.fn(),
  menus: [] as MenuRecordRaw[],
  routes: [] as RouteRecordRaw[],
}));

vi.mock('#/api/core/auth', () => ({ getAccessCodesApi: state.loadCodes }));
vi.mock('#/utils/browser-session', () => ({
  adminBrowser: {
    capture: () => () => !state.events.includes(state.invalidateAt),
  },
}));

vi.mock('@vben/constants', () => ({ LOGIN_PATH: '/auth/login' }));
vi.mock('@vben/preferences', () => ({
  preferences: { app: { defaultHomePath: '/analytics' }, transition: { progress: false } },
}));
vi.mock('@vben/stores', () => ({
  useAccessStore: () => state.access,
  useUserStore: () => state.user,
}));
vi.mock('@vben/utils', () => ({ startProgress: vi.fn(), stopProgress: vi.fn() }));
vi.mock('#/composables/account-preferences', () => ({
  loadAccountPreferences: async () => {
    await Promise.resolve();
    state.events.push('account preferences');
  },
}));
vi.mock('#/router/routes', () => ({
  accessRoutes: [],
  coreRouteNames: ['Root', 'Login'],
  protectedRouteNames: new Set(['Inbox', 'Profile']),
}));
vi.mock('#/api/core/user', () => ({ getUserInfoApi: async () => state.user.userInfo }));
vi.mock('../access', () => ({
  generateAccess: async ({ router }: { router: ReturnType<typeof createRouter> }) => {
    state.events.push('menus');
    state.routes.forEach((route) => router.addRoute('Root', route));
    return { accessibleMenus: state.menus, accessibleRoutes: state.routes };
  },
}));

const component = { template: '<div />' };
function routerForLogin() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/',
        name: 'Root',
        component,
        redirect: '/analytics',
        children: [{ path: '/profile', name: 'Profile', component }],
      },
      { path: '/auth/login', name: 'Login', component },
      { path: '/auth/account-setup', name: 'AccountSetup', component },
      { path: '/:path(.*)*', name: 'FallbackNotFound', component },
    ],
  });
  createRouterGuard(router);
  return router;
}

beforeEach(() => {
  state.invalidateAt = '';
  state.events = [];
  state.access.browserSession = '';
  state.access.accessCodes = [];
  state.loadCodes.mockReset().mockResolvedValue(['notification:template:manage']);
  state.access.isAccessChecked = false;
  state.access.accessMenus = [];
  state.access.accessRoutes = [];
  state.user.userInfo = { roles: ['qa_flow'], homePath: '/analytics', mustChangePassword: false };
  state.menus = [
    {
      name: '流程中心',
      path: '/flow-center',
      children: [
        { name: '我的待办', path: '/flow-center/todo' },
        { name: '发起流程', path: '/flow-center/start' },
      ],
    },
  ];
  state.routes = [
    {
      name: 'FlowCenter',
      path: '/flow-center',
      children: [
        { name: 'FlowTodo', path: '/flow-center/todo', component },
        { name: 'FlowStart', path: '/flow-center/start', component },
      ],
    },
  ];
});

describe('login landing with backend menu permissions', () => {
  it.each(['account preferences', 'menus'])(
    'does not publish routes or permission codes after an account switch during %s',
    async (stage) => {
      const router = routerForLogin();
      await router.push('/auth/login');
      state.access.browserSession = 'fixture';
      state.invalidateAt = stage;
      await router.push('/analytics');
      expect(router.currentRoute.value.name).toBe('Login');
      expect(state.access.isAccessChecked).toBe(false);
      expect(state.access.accessCodes).toEqual([]);
      expect(state.access.accessMenus).toEqual([]);
      expect(state.access.accessRoutes).toEqual([]);
    },
  );

  it("applies the account's preferences, language included, before fetching the menus", async () => {
    const router = routerForLogin();
    await router.push('/auth/login');
    state.access.browserSession = 'fixture';
    await router.push('/analytics');

    expect(state.events).toEqual(['account preferences', 'menus']);
  });

  it('lands a flow-only account on its first authorized page instead of analytics 404', async () => {
    const router = routerForLogin();
    await router.push('/auth/login');
    state.access.browserSession = 'fixture';
    await router.push('/analytics');
    expect(router.currentRoute.value.name).toBe('FlowTodo');
    expect(state.user.userInfo.homePath).toBe('/flow-center/todo');
    await router.push('/flow-center/start');
    await router.push('/');
    expect(router.currentRoute.value.name).toBe('FlowTodo');
  });

  it('keeps an authorized configured home page', async () => {
    state.routes.push({ name: 'Analytics', path: '/analytics', component });
    const router = routerForLogin();
    await router.push('/auth/login');
    state.access.browserSession = 'fixture';
    await router.push('/analytics');
    expect(router.currentRoute.value.name).toBe('Analytics');
  });

  it('does not reuse a previous account route as the new account home', async () => {
    const router = routerForLogin();
    router.addRoute('Root', { name: 'Analytics', path: '/analytics', component });
    await router.push('/auth/login');
    state.access.browserSession = 'fixture';
    await router.push('/analytics');
    expect(router.currentRoute.value.name).toBe('FlowTodo');
  });

  it('does not block manual visits to analytics when another authorized home is configured', async () => {
    state.user.userInfo.homePath = '/flow-center/start';
    state.routes.push({ name: 'Analytics', path: '/analytics', component });
    const router = routerForLogin();
    await router.push('/auth/login');
    state.access.browserSession = 'fixture';
    await router.push('/flow-center/start');
    await router.push('/analytics');
    expect(router.currentRoute.value.name).toBe('Analytics');
  });

  it.each([
    ['/flow-center/start?priority=high', '/flow-center/start?priority=high'],
    ['/system/user', '/flow-center/todo'],
  ])(
    'resolves the saved login target %s against current permissions',
    async (redirect, expected) => {
      const router = routerForLogin();
      await router.push({ path: '/auth/login', query: { redirect: encodeURIComponent(redirect) } });
      state.access.browserSession = 'fixture';
      await router.push('/analytics');
      expect(router.currentRoute.value.fullPath).toBe(expected);
    },
  );

  it.each([
    '//evil.example/phish',
    'https://evil.example/phish',
    String.raw`/\evil.example`,
    '%E0%A4%A',
  ])(
    'ignores a non in-app login target %s for a signed-in visit before menus load',
    async (redirect) => {
      state.access.browserSession = 'fixture';
      const router = routerForLogin();
      await router.push({ path: '/auth/login', query: { redirect: encodeURIComponent(redirect) } });
      expect(router.currentRoute.value.name).toBe('FlowTodo');
    },
  );

  it('keeps an in-app login target for a signed-in visit before menus load', async () => {
    state.access.browserSession = 'fixture';
    const router = routerForLogin();
    await router.push({
      path: '/auth/login',
      query: { redirect: encodeURIComponent('/flow-center/start?priority=high') },
    });
    expect(router.currentRoute.value.fullPath).toBe('/flow-center/start?priority=high');
  });

  // 首次登录要修改初始密码、被要求绑定二次验证时，进后台的任何页面都转到登录页布局里的账号安全设置页。
  it('sends an account that must change the initial password to the account setup page', async () => {
    state.user.userInfo.mustChangePassword = true;
    const router = routerForLogin();
    await router.push('/auth/login');
    state.access.browserSession = 'fixture';
    await router.push('/analytics');
    expect(router.currentRoute.value.path).toBe('/auth/account-setup');
    await router.push('/profile');
    expect(router.currentRoute.value.path).toBe('/auth/account-setup');
  });

  it('sends an account that must bind two-factor verification to the account setup page', async () => {
    Object.assign(state.user.userInfo, { mfaSetupRequired: true });
    const router = routerForLogin();
    await router.push('/auth/login');
    state.access.browserSession = 'fixture';
    await router.push('/analytics');
    expect(router.currentRoute.value.path).toBe('/auth/account-setup');
  });

  it('uses the existing profile page when no business page is granted', async () => {
    state.menus = [];
    state.routes = [];
    const router = routerForLogin();
    await router.push('/auth/login');
    state.access.browserSession = 'fixture';
    await router.push('/analytics');
    expect(router.currentRoute.value.name).toBe('Profile');
  });

  it('skips external, disabled and visible-but-forbidden menu destinations', async () => {
    state.routes.unshift({
      name: 'Denied',
      path: '/denied',
      component,
      meta: { menuVisibleWithForbidden: true, title: 'Denied' },
    });
    state.menus.unshift(
      { name: 'External', path: 'https://example.invalid' },
      { name: 'Disabled', path: '/profile', disabled: true },
      { name: 'Denied', path: '/denied' },
    );
    const router = routerForLogin();
    await router.push('/auth/login');
    state.access.browserSession = 'fixture';
    await router.push('/analytics');
    expect(router.currentRoute.value.name).toBe('FlowTodo');
  });

  it('keeps a real unknown URL as 404 outside the login landing flow', async () => {
    const router = routerForLogin();
    state.access.browserSession = 'fixture';
    await router.push('/unknown-page');
    expect(router.currentRoute.value.name).toBe('FallbackNotFound');
  });

  it('returns a signed-in account from the login page to its accessible home', async () => {
    const router = routerForLogin();
    await router.push('/auth/login');
    state.access.browserSession = 'fixture';
    await router.push('/analytics');
    await router.push('/auth/login?redirect=%25invalid');
    expect(router.currentRoute.value.name).toBe('FlowTodo');
  });
});

it('refreshes persisted button permissions when rebuilding authorized routes', async () => {
  const router = routerForLogin();
  state.access.browserSession = 'fixture';
  state.access.accessCodes = ['permission:revoked'];
  await router.push('/analytics');
  expect(state.access.accessCodes).toEqual(['notification:template:manage']);
  await router.push('/flow-center/start');
  expect(state.loadCodes).toHaveBeenCalledTimes(1);
});
