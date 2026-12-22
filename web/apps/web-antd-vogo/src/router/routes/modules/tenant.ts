import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:building-2',
      order: 3,
      title: 'navigation.Tenant',
    },
    name: 'Tenant',
    path: '/tenant',
    children: [
      {
        name: 'TenantList',
        path: '/tenant/list',
        component: () => import('#/views/tenant/list/index.vue'),
        meta: { icon: 'lucide:list', title: 'navigation.TenantList' },
      },
      {
        name: 'TenantPackage',
        path: '/tenant/package',
        component: () => import('#/views/tenant/package/index.vue'),
        meta: { icon: 'lucide:package', title: 'navigation.TenantPackage' },
      },
      {
        name: 'TenantCommerce',
        path: '/tenant/commerce',
        component: () => import('#/views/tenant/commerce/index.vue'),
        meta: { icon: 'lucide:credit-card', title: 'navigation.TenantCommerce' },
      },
      {
        name: 'TenantPaymentConfig',
        path: '/tenant/payment-config',
        component: () => import('#/views/tenant/payment-config/index.vue'),
        meta: { icon: 'lucide:settings-2', title: 'navigation.TenantPaymentConfig' },
      },
      {
        name: 'PlatformMemberOAuthApps',
        path: '/tenant/login-apps',
        component: () => import('#/views/member/auth/index.vue'),
        meta: { icon: 'lucide:key-round', title: 'navigation.PlatformMemberOAuthApps' },
      },
      {
        name: 'TenantBackup',
        path: '/tenant/backup',
        component: () => import('#/views/tenant/backup/index.vue'),
        meta: { icon: 'lucide:archive-restore', title: 'navigation.TenantBackup' },
      },
    ],
  },
];

export default routes;
