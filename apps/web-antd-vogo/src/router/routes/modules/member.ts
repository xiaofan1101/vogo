import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:users-round",
      order: 12,
      title: "会员管理",
    },
    name: "Member",
    path: "/member",
    children: [
      {
        name: "TenantMemberList",
        path: "/member/list",
        component: () => import("#/views/member/list/index.vue"),
        meta: { icon: "lucide:user-round", title: "会员列表" },
      },
      {
        name: "TenantMemberLevel",
        path: "/member/level",
        component: () => import("#/views/member/level/index.vue"),
        meta: { icon: "lucide:badge", title: "会员等级" },
      },
      {
        name: "TenantMemberPointsLog",
        path: "/member/points-log",
        component: () => import("#/views/member/points-log/index.vue"),
        meta: { icon: "lucide:coins", title: "积分流水" },
      },
      {
        name: "TenantMemberLoginLog",
        path: "/member/login-log",
        component: () => import("#/views/member/login-log/index.vue"),
        meta: { icon: "lucide:log-in", title: "会员登录日志" },
      },
    ],
  },
];

export default routes;
