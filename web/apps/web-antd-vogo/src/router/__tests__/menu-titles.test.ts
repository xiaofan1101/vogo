import type { RouteRecordRaw } from 'vue-router';

import type { RouteRecordStringComponent } from '@vben/types';

import { createMemoryHistory, createRouter } from 'vue-router';

import { useAccessStore, useTabbarStore } from '@vben/stores';
import { generateMenus } from '@vben/utils';

import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { collectMenuTitles, createMenuTitleSource } from '../menu-titles';

const api = vi.hoisted(() => ({ getAllMenus: vi.fn() }));
vi.mock('#/api', () => ({ getAllMenusApi: api.getAllMenus }));

const component = { template: '<div />' };

function backendMenus(system: string, users: string): RouteRecordStringComponent[] {
  return [
    {
      component: 'BasicLayout',
      meta: { title: system },
      name: 'System',
      path: '/system',
      children: [
        {
          component: '/system/user/index',
          meta: { title: users },
          name: 'UserManagement',
          path: '/system/user',
        },
      ],
    },
  ];
}

function setup() {
  const routes: RouteRecordRaw[] = [
    {
      meta: { title: '系统管理' },
      name: 'System',
      path: '/system',
      children: [
        { component, meta: { title: '用户管理' }, name: 'UserManagement', path: '/system/user' },
      ],
    },
  ];
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      ...routes,
      { component, meta: { title: 'navigation.Profile' }, name: 'Profile', path: '/profile' },
    ],
  });
  const access = useAccessStore();
  access.setAccessRoutes(routes);
  access.setAccessMenus(generateMenus(routes, router));
  access.setIsAccessChecked(true);
  const tabbar = useTabbarStore();
  tabbar.tabs = [
    {
      fullPath: '/system/user',
      meta: { title: '用户管理' },
      name: 'UserManagement',
      path: '/system/user',
    },
  ] as never;
  return { access, router, source: createMenuTitleSource(router), tabbar };
}

function titleOf(router: ReturnType<typeof createRouter>, name: string) {
  return router.getRoutes().find((record) => record.name === name)?.meta.title;
}

beforeEach(() => {
  setActivePinia(createPinia());
  api.getAllMenus.mockReset();
});

describe('built-in menu titles follow the interface language', () => {
  it('collects the title of every backend menu by route name', () => {
    expect([...collectMenuTitles(backendMenus('System Management', 'Users'))]).toEqual([
      ['System', 'System Management'],
      ['UserManagement', 'Users'],
    ]);
  });

  it('fetches the menus in the requested language once the menus exist', async () => {
    const { source } = setup();
    api.getAllMenus.mockResolvedValue(backendMenus('System Management', 'Users'));

    const titles = await source.load('en-US');

    expect(api.getAllMenus).toHaveBeenCalledWith('en-US');
    expect(titles?.get('UserManagement')).toBe('Users');
  });

  it('does not fetch before login and ignores a failed fetch', async () => {
    const { access, source } = setup();
    access.setIsAccessChecked(false);
    expect(await source.load('en-US')).toBeNull();
    expect(api.getAllMenus).not.toHaveBeenCalled();

    access.setIsAccessChecked(true);
    api.getAllMenus.mockRejectedValue(new Error('offline'));
    expect(await source.load('en-US')).toBeNull();
  });

  it('renames the routes, the sidebar menu and the open tabs, leaving frontend titles alone', () => {
    const { access, router, source, tabbar } = setup();

    source.apply(collectMenuTitles(backendMenus('System Management', 'Users')));

    expect(titleOf(router, 'UserManagement')).toBe('Users');
    expect(titleOf(router, 'Profile')).toBe('navigation.Profile');
    expect(access.accessMenus[0]?.name).toBe('System Management');
    expect(access.accessMenus[0]?.children?.[0]?.name).toBe('Users');
    expect(tabbar.tabs[0]?.meta.title).toBe('Users');
  });

  it('renames the page being shown so the browser tab title follows', async () => {
    const { router, source } = setup();
    await router.push('/system/user');

    source.apply(collectMenuTitles(backendMenus('System Management', 'Users')));

    expect(router.currentRoute.value.meta.title).toBe('Users');
  });

  it('remembers the current titles so a failed language switch can put them back', () => {
    const { router, source } = setup();
    const english = collectMenuTitles(backendMenus('System Management', 'Users'));
    const previous = source.snapshot(english.keys());

    source.apply(english);
    source.apply(previous);

    expect(titleOf(router, 'System')).toBe('系统管理');
    expect(titleOf(router, 'UserManagement')).toBe('用户管理');
  });
});
