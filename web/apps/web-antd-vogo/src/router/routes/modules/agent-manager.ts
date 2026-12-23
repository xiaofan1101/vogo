import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    name: 'AgentManager',
    path: '/agent-manager',
    redirect: '/agent-manager/environments',
    meta: {
      icon: 'lucide:network',
      order: 11,
      title: 'navigation.AgentManager',
    },
    children: [
      {
        name: 'AgentRuntimeEnvironments',
        path: '/agent-manager/environments',
        component: () => import('#/views/agent-manager/environments/index.vue'),
        meta: { icon: 'lucide:layers-3', title: 'navigation.AgentRuntimeEnvironments' },
      },
      {
        name: 'AgentNodes',
        path: '/agent-manager/nodes',
        component: () => import('#/views/agent-manager/nodes/index.vue'),
        meta: { icon: 'lucide:monitor-dot', title: 'navigation.AgentNodes' },
      },
      {
        name: 'AgentConfiguration',
        path: '/agent-manager/configuration',
        component: () => import('#/views/agent-manager/configuration/index.vue'),
        meta: { icon: 'lucide:sliders-horizontal', title: 'navigation.AgentConfiguration' },
      },
      {
        name: 'AgentDiagnostics',
        path: '/agent-manager/diagnostics',
        component: () => import('#/views/agent-manager/diagnostics/index.vue'),
        meta: { icon: 'lucide:activity', title: 'navigation.AgentDiagnostics' },
      },
    ],
  },
];

export default routes;
