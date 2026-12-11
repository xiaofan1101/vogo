import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:workflow',
      order: 12,
      title: 'navigation.JobCenter',
    },
    name: 'JobCenter',
    path: '/task-center',
    redirect: '/task-center/overview',
    children: [
      {
        name: 'JobCenterOverview',
        path: '/task-center/overview',
        component: () => import('#/views/task-center/overview/index.vue'),
        meta: { icon: 'lucide:gauge', title: 'navigation.JobCenterOverview' },
      },
      {
        name: 'JobCenterJobs',
        path: '/task-center/jobs',
        component: () => import('#/views/task-center/jobs/index.vue'),
        meta: { icon: 'lucide:list-checks', title: 'navigation.JobCenterJobs' },
      },
      {
        name: 'JobCenterConfiguration',
        path: '/task-center/configuration',
        component: () => import('#/views/task-center/configuration/index.vue'),
        meta: { icon: 'lucide:settings-2', title: 'navigation.JobCenterConfiguration' },
      },
      {
        name: 'JobCenterExecutions',
        path: '/task-center/executions',
        component: () => import('#/views/task-center/executions/index.vue'),
        meta: { icon: 'lucide:scroll-text', title: 'navigation.JobCenterExecutions' },
      },
      {
        name: 'JobCenterAlerts',
        path: '/task-center/alerts',
        component: () => import('#/views/task-center/alerts/index.vue'),
        meta: { icon: 'lucide:bell-ring', title: 'navigation.JobCenterAlerts' },
      },
    ],
  },
];

export default routes;
