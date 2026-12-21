import type { RouteRecordRaw } from 'vue-router';
const routes: RouteRecordRaw[] = [
  {
    name: 'APIManagement',
    path: '/api-management',
    meta: { title: 'navigation.APIManagement', icon: 'lucide:plug-zap', order: 10 },
    children: [
      {
        name: 'APIRegistry',
        path: '/api-management/apis',
        component: () => import('#/views/api-management/apis/index.vue'),
        meta: { title: 'navigation.APIRegistry', icon: 'lucide:code-xml' },
      },
      {
        name: 'APIApps',
        path: '/api-management/apps',
        component: () => import('#/views/api-management/apps/index.vue'),
        meta: { title: 'navigation.APIApps', icon: 'lucide:app-window' },
      },
      {
        name: 'APICallLogs',
        path: '/api-management/logs',
        component: () => import('#/views/api-management/call-logs/index.vue'),
        meta: { title: 'navigation.APICallLogs', icon: 'lucide:scroll-text' },
      },
    ],
  },
];
export default routes;
