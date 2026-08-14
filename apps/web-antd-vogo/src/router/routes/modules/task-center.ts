import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:workflow',
      order: 2,
      title: 'navigation.JobCenter',
    },
    name: 'TaskCenter',
    path: '/task-center',
    redirect: '/task-center/overview',
    children: [
      {
        name: 'TaskCenterOverview',
        path: '/task-center/overview',
        component: () => import('#/views/task-center/overview/index.vue'),
        meta: { icon: 'lucide:gauge', title: 'navigation.JobCenterOverview' },
      },
      {
        name: 'TaskCenterJobs',
        path: '/task-center/jobs',
        component: () => import('#/views/task-center/jobs/index.vue'),
        meta: { icon: 'lucide:list-checks', title: 'navigation.JobCenterJobs' },
      },
      {
        name: 'TaskCenterConfiguration',
        path: '/task-center/configuration',
        component: () => import('#/views/task-center/configuration/index.vue'),
        meta: { icon: 'lucide:settings-2', title: 'navigation.JobCenterConfiguration' },
      },
      {
        name: 'TaskCenterExecutions',
        path: '/task-center/executions',
        component: () => import('#/views/task-center/executions/index.vue'),
        meta: { icon: 'lucide:scroll-text', title: 'navigation.JobCenterExecutions' },
      },
      {
        name: 'TaskCenterAlerts',
        path: '/task-center/alerts',
        component: () => import('#/views/task-center/alerts/index.vue'),
        meta: { icon: 'lucide:bell-ring', title: 'navigation.JobCenterAlerts' },
      },
    ],
  },
];

export default routes;
