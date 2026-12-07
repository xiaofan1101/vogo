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
        name: 'OnlineUser',
        path: '/monitor/online',
        component: () => import('#/views/monitor/online/index.vue'),
        meta: { icon: 'lucide:users', title: 'navigation.OnlineUser' },
      },
      {
        name: 'ServerMonitor',
        path: '/monitor/server',
        component: () => import('#/views/monitor/server/index.vue'),
        meta: { icon: 'lucide:server', title: 'navigation.ServerMonitor' },
      },
      {
        name: 'OperLogManagement',
        path: '/monitor/oper-log',
        component: () => import('#/views/system/oper-log/index.vue'),
        meta: { icon: 'lucide:file-text', title: 'navigation.OperLogManagement' },
      },
      {
        name: 'LoginLogManagement',
        path: '/monitor/login-log',
        component: () => import('#/views/system/login-log/index.vue'),
        meta: { icon: 'lucide:log-in', title: 'navigation.LoginLogManagement' },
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
      {
        name: 'LogForward',
        path: '/monitor/log-forward',
        component: () => import('#/views/monitor/log-forward/index.vue'),
        meta: { icon: 'lucide:send', title: 'navigation.LogForward' },
      },
      {
        name: 'ServerProfiling',
        path: '/monitor/profiling',
        component: () => import('#/views/monitor/profiling/index.vue'),
        meta: { icon: 'lucide:flame', title: 'navigation.ServerProfiling' },
      },
    ],
  },
];

export default routes;
