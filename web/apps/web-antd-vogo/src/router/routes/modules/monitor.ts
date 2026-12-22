import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:activity',
      order: 2,
      title: 'navigation.Monitor',
    },
    name: 'Monitor',
    path: '/monitor',
    children: [
      {
        name: 'MonitorOverview',
        path: '/monitor/overview',
        component: () => import('#/views/monitor/overview/index.vue'),
        meta: { icon: 'lucide:gauge', title: 'navigation.MonitorOverview' },
      },
      {
        name: 'ServerMonitor',
        path: '/monitor/server',
        component: () => import('#/views/monitor/server/index.vue'),
        meta: { icon: 'lucide:server', title: 'navigation.ServerMonitor' },
      },
      {
        name: 'MonitorRequest',
        path: '/monitor/request',
        component: () => import('#/views/monitor/request/index.vue'),
        meta: { icon: 'lucide:chart-no-axes-combined', title: 'navigation.MonitorRequest' },
      },
      {
        name: 'MonitorAlertRule',
        path: '/monitor/alert-rule',
        component: () => import('#/views/monitor/alert-rule/index.vue'),
        meta: { icon: 'lucide:bell-ring', title: 'navigation.MonitorAlertRule' },
      },
      {
        name: 'MonitorAlertIncident',
        path: '/monitor/alert-incident',
        component: () => import('#/views/monitor/alert-incident/index.vue'),
        meta: { icon: 'lucide:triangle-alert', title: 'navigation.MonitorAlertIncident' },
      },
    ],
  },
];

export default routes;
