import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: { icon: 'lucide:server', order: 11, title: 'navigation.ServerCenter' },
    name: 'ServerCenter',
    path: '/server-center',
    children: [
      {
        name: 'ServerNodes',
        path: '/server-center/nodes',
        component: () => import('#/views/server-center/nodes/index.vue'),
        meta: { icon: 'lucide:server-cog', title: 'navigation.ServerNodes' },
      },
      {
        name: 'ServerProfiling',
        path: '/server-center/profiling',
        component: () => import('#/views/server-center/profiling/index.vue'),
        meta: { icon: 'lucide:flame', title: 'navigation.ServerProfiling' },
      },
      {
        name: 'ServerEncryption',
        path: '/server-center/encryption',
        component: () => import('#/views/server-center/encryption/index.vue'),
        meta: { icon: 'lucide:lock-keyhole', title: 'navigation.ServerEncryption' },
      },
    ],
  },
];

export default routes;
