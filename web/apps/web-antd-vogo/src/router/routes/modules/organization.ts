import type { RouteRecordRaw } from 'vue-router';

/**
 * Organization: users, departments, posts and identity sources. Their page paths and permission
 * codes stay under /system and system:, only the menu moved out of System.
 */
const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:contact-round',
      order: 0,
      title: 'navigation.Organization',
    },
    name: 'Organization',
    path: '/organization',
    children: [
      {
        name: 'UserManagement',
        path: '/system/user',
        component: () => import('#/views/system/user/index.vue'),
        meta: { icon: 'lucide:users', title: 'navigation.UserManagement' },
      },
      {
        name: 'DeptManagement',
        path: '/system/dept',
        component: () => import('#/views/system/dept/index.vue'),
        meta: { icon: 'lucide:building-2', title: 'navigation.DeptManagement' },
      },
      {
        name: 'PostManagement',
        path: '/system/post',
        component: () => import('#/views/system/post/index.vue'),
        meta: { icon: 'lucide:briefcase', title: 'navigation.PostManagement' },
      },
      {
        name: 'IdentitySourceManagement',
        path: '/system/identity-source',
        component: () => import('#/views/system/identity-source/index.vue'),
        meta: { icon: 'lucide:network', title: 'navigation.IdentitySourceManagement' },
      },
    ],
  },
];

export default routes;
