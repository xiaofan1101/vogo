import { createMemoryHistory, createRouter } from 'vue-router';

import { describe, expect, it } from 'vitest';

import {
  notificationLegacyRedirect,
  withNotificationCenterLanding,
} from '../../utils/notification-center-route';

function notificationMenu(paths: string[], redirect?: string) {
  return {
    name: 'NotificationCenter',
    path: '/notification-center',
    component: '',
    redirect,
    meta: { title: '通知中心' },
    children: paths.map((path) => ({
      name: path,
      path: `/notification-center/${path}`,
      component: '',
      meta: { title: path },
    })),
  };
}

async function visitCenter(paths: string[], redirect?: string) {
  const routes = withNotificationCenterLanding([notificationMenu(paths, redirect)]);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: routes.map((route) => ({
      name: route.name,
      path: route.path,
      redirect: route.redirect,
      component: { render: () => null },
      children: (route.children ?? []).map((child) => ({
        name: child.name,
        path: child.path,
        component: { render: () => null },
      })),
    })),
  });
  await router.push('/notification-center');
  return router.currentRoute.value.path;
}

describe('notification center directory landing', () => {
  it('opens the accessible nested template page without assuming general-template permission', () => {
    const menu = notificationMenu([]);
    menu.children = [
      {
        ...notificationMenu(['templates/sms']),
        name: 'NotificationTemplateCenter',
        path: '/notification-center/templates',
      },
    ];
    const [root] = withNotificationCenterLanding([menu]);
    expect(root?.redirect).toBe('/notification-center/templates');
    expect(root?.children?.[0]?.redirect).toBe('/notification-center/templates/sms');
  });

  it('redirects old bookmarks with filters intact and leaves unrelated routes alone', () => {
    expect(
      notificationLegacyRedirect({
        path: '/sms/template',
        query: { deleted: 'true' },
        hash: '#preview',
      }),
    ).toEqual({
      path: '/notification-center/templates/sms',
      query: { deleted: 'true' },
      hash: '#preview',
      replace: true,
    });
    expect(notificationLegacyRedirect({ path: '/system/notice', query: {}, hash: '' })?.path).toBe(
      '/notification-center/publish',
    );
    expect(
      notificationLegacyRedirect({ path: '/system/user', query: {}, hash: '' }),
    ).toBeUndefined();
  });
  it('opens the inbox instead of rendering an empty directory', async () => {
    expect(await visitCenter(['deliveries', 'inbox', 'channels'])).toBe(
      '/notification-center/inbox',
    );
  });

  it('only chooses a child returned in the current users accessible menu', async () => {
    expect(await visitCenter(['channels'])).toBe('/notification-center/channels');
  });

  it('preserves an explicitly configured landing and unrelated menus', async () => {
    expect(await visitCenter(['inbox', 'channels'], '/notification-center/channels')).toBe(
      '/notification-center/channels',
    );
    const unrelated = { name: 'System', path: '/system', component: '', meta: { title: '系统' } };
    expect(withNotificationCenterLanding([unrelated])).toEqual([unrelated]);
  });
});
