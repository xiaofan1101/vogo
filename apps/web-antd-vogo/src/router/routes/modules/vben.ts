import type { RouteRecordRaw } from 'vue-router';

import { $t } from '#/locales';

const routes: RouteRecordRaw[] = [
  {
    name: 'Profile',
    path: '/profile',
    component: () => import('#/views/_core/profile/index.vue'),
    meta: {
      icon: 'lucide:user',
      hideInMenu: true,
      title: $t('page.auth.profile'),
    },
  },
  {
    name: 'Inbox',
    path: '/inbox',
    component: () => import('#/views/_core/inbox/index.vue'),
    meta: {
      icon: 'lucide:inbox',
      hideInMenu: true,
      title: '消息中心',
    },
  },
];

export default routes;
