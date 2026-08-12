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
    ],
  },
];

export default routes;
