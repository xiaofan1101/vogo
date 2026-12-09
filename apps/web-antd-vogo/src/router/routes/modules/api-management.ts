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
        name: 'APITokens',
        path: '/api-management/tokens',
        component: () => import('#/views/api-management/tokens/index.vue'),
        meta: { title: 'navigation.APITokens', icon: 'lucide:key-round' },
      },
    ],
  },
];
export default routes;
