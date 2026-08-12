import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:radio-tower',
      order: 2,
      title: '配置中心',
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
          title: '配置管理',
        },
      },
      {
        name: 'ConfigCenterRelease',
        path: '/config-center/releases',
        component: () => import('#/views/config-center/releases/index.vue'),
        meta: { icon: 'lucide:history', title: '发布管理' },
      },
      {
        name: 'ConfigCenterAccess',
        path: '/config-center/access',
        component: () => import('#/views/config-center/access/index.vue'),
        meta: { icon: 'lucide:key-round', title: '接入管理' },
      },
    ],
  },
];

export default routes;
