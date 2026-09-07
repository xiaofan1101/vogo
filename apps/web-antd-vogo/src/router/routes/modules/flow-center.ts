import type { RouteRecordRaw } from 'vue-router';
const routes: RouteRecordRaw[] = [
  {
    name: 'FlowCenter',
    path: '/flow-center',
    meta: { title: 'navigation.FlowCenter', icon: 'lucide:workflow', order: 12 },
    children: [
      {
        name: 'FlowTodo',
        path: '/flow-center/todo',
        component: () => import('#/views/flow-center/todo.vue'),
        meta: { title: 'navigation.FlowTodo', icon: 'lucide:clipboard-check' },
      },
      {
        name: 'FlowLaunch',
        path: '/flow-center/start',
        component: () => import('#/views/flow-center/start.vue'),
        meta: { title: 'navigation.FlowLaunch', icon: 'lucide:send' },
      },
      {
        name: 'FlowInstances',
        path: '/flow-center/instances',
        component: () => import('#/views/flow-center/instances.vue'),
        meta: { title: 'navigation.FlowInstances', icon: 'lucide:git-pull-request' },
      },
      {
        name: 'FlowDefinitions',
        path: '/flow-center/definitions',
        component: () => import('#/views/flow-center/definitions.vue'),
        meta: { title: 'navigation.FlowDefinitions', icon: 'lucide:workflow' },
      },
      {
        name: 'FlowHealth',
        path: '/flow-center/health',
        component: () => import('#/views/flow-center/health.vue'),
        meta: { title: 'navigation.FlowHealth', icon: 'lucide:heart-pulse' },
      },
      {
        name: 'FlowRuntime',
        path: '/flow-center/runtime',
        component: () => import('#/views/flow-center/runtime.vue'),
        meta: { title: 'navigation.FlowRuntime', icon: 'lucide:settings' },
      },
    ],
  },
];
export default routes;
