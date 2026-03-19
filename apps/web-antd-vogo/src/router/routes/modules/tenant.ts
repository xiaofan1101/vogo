import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:building-2",
      order: 5,
      title: "租户管理",
    },
    name: "Tenant",
    path: "/tenant",
    children: [
      {
        name: "TenantPackage",
        path: "/tenant/package",
        component: () => import("#/views/tenant/package/index.vue"),
        meta: { icon: "lucide:package", title: "套餐管理" },
      },
      {
        name: "TenantList",
        path: "/tenant/list",
        component: () => import("#/views/tenant/list/index.vue"),
        meta: { icon: "lucide:list", title: "租户列表" },
      },
      {
        name: "TenantDetail",
        path: "/tenant/detail/:id",
        component: () => import("#/views/tenant/detail/index.vue"),
        meta: { hideInMenu: true, title: "租户详情" },
      },
    ],
  },
];

export default routes;
