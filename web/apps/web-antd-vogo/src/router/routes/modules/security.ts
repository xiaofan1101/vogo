import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: { icon: 'lucide:shield-check', order: 2, title: 'navigation.SecurityCenter' },
    name: 'SecurityCenter',
    path: '/security',
    children: [
      {
        name: 'OnlineUser',
        path: '/security/online',
        component: () => import('#/views/security/online/index.vue'),
        meta: { icon: 'lucide:users', title: 'navigation.OnlineUser' },
      },
      {
        name: 'LoginAlerts',
        path: '/security/login-alerts',
        component: () => import('#/views/security/login-alerts/index.vue'),
        meta: { icon: 'lucide:shield-alert', title: 'navigation.LoginAlerts' },
      },
      {
        name: 'LoginLogManagement',
        path: '/security/login-log',
        component: () => import('#/views/security/login-log/index.vue'),
        meta: { icon: 'lucide:log-in', title: 'navigation.LoginLogManagement' },
      },
      {
        name: 'OperLogManagement',
        path: '/security/oper-log',
        component: () => import('#/views/security/oper-log/index.vue'),
        meta: { icon: 'lucide:file-text', title: 'navigation.OperLogManagement' },
      },
      {
        name: 'LoginPolicy',
        path: '/security/login-policy',
        component: () => import('#/views/security/login-policy/index.vue'),
        meta: { icon: 'lucide:key-round', title: 'navigation.LoginPolicy' },
      },
      {
        name: 'IpAccess',
        path: '/security/ip-access',
        component: () => import('#/views/security/ip-access/index.vue'),
        meta: { icon: 'lucide:list-filter', title: 'navigation.IpAccess' },
      },
      {
        name: 'NetworkSecurity',
        path: '/security/network',
        component: () => import('#/views/security/network/index.vue'),
        meta: { icon: 'lucide:shield-ellipsis', title: 'navigation.NetworkSecurity' },
      },
    ],
  },
];

export default routes;
