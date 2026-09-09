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
        name: 'MemberAuth',
        path: '/member/auth',
        component: () => import('#/views/member/auth/index.vue'),
        meta: { icon: 'lucide:shield-check', title: 'navigation.MemberAuth' },
      },
      {
        name: 'PlatformMemberOAuthApps',
        path: '/member/platform-apps',
        component: () => import('#/views/member/auth/index.vue'),
        meta: { icon: 'lucide:key-round', title: 'navigation.PlatformMemberOAuthApps' },
      },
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
      {
        name: 'TenantMemberGroup',
        path: '/member/group',
        component: () => import('#/views/member/group/index.vue'),
        meta: { icon: 'lucide:users-round', title: 'navigation.TenantMemberGroup' },
      },
      {
        name: 'TenantMemberBalanceLog',
        path: '/member/balance-log',
        component: () => import('#/views/member/balance-log/index.vue'),
        meta: { icon: 'lucide:wallet-cards', title: 'navigation.TenantMemberBalanceLog' },
      },
      {
        name: 'TenantMemberCheckin',
        path: '/member/checkin',
        component: () => import('#/views/member/checkin/index.vue'),
        meta: { icon: 'lucide:calendar-check', title: 'navigation.TenantMemberCheckin' },
      },
      {
        name: 'TenantMemberNotice',
        path: '/member/notice',
        component: () => import('#/views/member/notice/index.vue'),
        meta: { icon: 'lucide:mail', title: 'navigation.TenantMemberNotice' },
      },
      {
        name: 'TenantMemberMenu',
        path: '/member/menu',
        component: () => import('#/views/member/menu/index.vue'),
        meta: { icon: 'lucide:panel-top', title: 'navigation.TenantMemberMenu' },
      },
    ],
  },
];

export default routes;
