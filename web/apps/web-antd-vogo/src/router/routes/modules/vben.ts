import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    name: 'Profile',
    path: '/profile',
    component: () => import('#/views/_core/profile/index.vue'),
    meta: {
      icon: 'lucide:user',
      hideInMenu: true,
      title: 'navigation.Profile',
    },
  },
  {
    name: 'Inbox',
    path: '/inbox',
    component: () => import('#/views/_core/inbox/index.vue'),
    meta: {
      // ?id= only selects the open message, so every message shares one tab.
      fullPathKey: false,
      icon: 'lucide:inbox',
      hideInMenu: true,
      title: 'navigation.Inbox',
    },
  },
];

export default routes;
