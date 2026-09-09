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
        name: 'ConfigCenterInstances',
        path: '/config-center/instances',
        component: () => import('#/views/config-center/instances/index.vue'),
        meta: { icon: 'lucide:key-round', title: 'navigation.ConfigCenterInstances' },
      },
    ],
  },
];

export default routes;
