import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:building-2",
      order: 3,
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
        name: "TenantCommerce",
        path: "/tenant/commerce",
        component: () => import("#/views/tenant/commerce/index.vue"),
        meta: { icon: "lucide:credit-card", title: "订阅订单" },
      },
      {
        name: "TenantPaymentConfig",
        path: "/tenant/payment-config",
        component: () => import("#/views/tenant/payment-config/index.vue"),
        meta: { icon: "lucide:settings-2", title: "支付配置" },
      },
      {
        name: "TenantBackup",
        path: "/tenant/backup",
        component: () => import("#/views/tenant/backup/index.vue"),
        meta: { icon: "lucide:archive-restore", title: "备份恢复" },
      },
      {
        name: "PlatformAudit",
        path: "/tenant/audit",
        component: () => import("#/views/tenant/audit/index.vue"),
        meta: { icon: "lucide:shield-check", title: "平台审计" },
      },
    ],
  },
];

export default routes;
