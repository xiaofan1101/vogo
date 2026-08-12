import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:code',
      order: 6,
      title: 'navigation.DevTools',
    },
    name: 'DevTools',
    path: '/dev',
    children: [
      {
        name: 'CodeGenerator',
        path: '/dev/gen',
        component: () => import('#/views/dev/gen/index.vue'),
        meta: { icon: 'lucide:file-code', title: 'navigation.CodeGenerator' },
      },
      {
        name: 'VisualCodeGenerator',
        path: '/dev/gen/visual',
        component: () => import('#/views/dev/gen/visual.vue'),
        meta: { icon: 'lucide:blocks', title: 'navigation.VisualCodeGenerator' },
      },
      {
        name: 'GenConfig',
        path: '/dev/gen/config/:id',
        component: () => import('#/views/dev/gen/config.vue'),
        meta: {
          activePath: '/dev/gen',
          hideInMenu: true,
          title: 'navigation.GenConfig',
        },
      },
    ],
  },
];

export default routes;
