import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:users-round',
      order: 4,
      title: 'navigation.Member',
    },
    name: 'Member',
    path: '/member',
    children: [
      {
        name: 'TenantMemberList',
        path: '/member/list',
        component: () => import('#/views/member/list/index.vue'),
        meta: { icon: 'lucide:user-round', title: 'navigation.TenantMemberList' },
      },
      {
        name: 'TenantMemberLevel',
        path: '/member/level',
        component: () => import('#/views/member/level/index.vue'),
        meta: { icon: 'lucide:badge', title: 'navigation.TenantMemberLevel' },
      },
      {
        name: 'TenantMemberPointsLog',
        path: '/member/points-log',
        component: () => import('#/views/member/points-log/index.vue'),
        meta: { icon: 'lucide:coins', title: 'navigation.TenantMemberPointsLog' },
      },
      {
        name: 'TenantMemberLoginLog',
        path: '/member/login-log',
        component: () => import('#/views/member/login-log/index.vue'),
        meta: { icon: 'lucide:log-in', title: 'navigation.TenantMemberLoginLog' },
      },
    ],
  },
];

export default routes;
