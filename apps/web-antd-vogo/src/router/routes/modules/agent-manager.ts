import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    name: 'AgentManager',
    path: '/agent-manager',
    component: () => import('#/views/agent-manager/index.vue'),
    meta: {
      icon: 'lucide:network',
      order: 3,
      title: 'navigation.AgentManager',
    },
  },
];

export default routes;
