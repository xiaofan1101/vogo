import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:radio-tower',
      order: 2,
      title: 'navigation.ConfigCenter',
    },
    name: 'ConfigCenter',
    path: '/config-center',
    redirect: '/config-center/config',
    children: [
      {
        name: 'ConfigCenterConfig',
        path: '/config-center/config',
        component: () => import('#/views/config-center/config/index.vue'),
        meta: {
          fullPathKey: false,
          icon: 'lucide:sliders-horizontal',
          title: 'navigation.ConfigCenterConfig',
        },
      },
      {
        name: 'ConfigCenterRelease',
        path: '/config-center/releases',
        component: () => import('#/views/config-center/releases/index.vue'),
        meta: { icon: 'lucide:history', title: 'navigation.ConfigCenterRelease' },
      },
      {
        name: 'ConfigCenterAccess',
        path: '/config-center/access',
        component: () => import('#/views/config-center/access/index.vue'),
        meta: { icon: 'lucide:key-round', title: 'navigation.ConfigCenterAccess' },
      },
    ],
  },
];

export default routes;
