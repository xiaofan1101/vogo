import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:server-cog",
      order: 21,
      title: "运维管理",
    },
    name: "Ops",
    path: "/ops",
    children: [
      {
        name: "OpsOverview",
        path: "/ops/overview",
        component: () => import("#/views/ops/overview/index.vue"),
        meta: { icon: "lucide:gauge", title: "运维总览" },
      },
      {
        name: "OpsCronLog",
        path: "/ops/cron-log",
        component: () => import("#/views/ops/cron-log/index.vue"),
        meta: { icon: "lucide:scroll-text", title: "任务日志" },
      },
      {
        name: "OpsMigration",
        path: "/ops/migration",
        component: () => import("#/views/ops/migration/index.vue"),
        meta: { icon: "lucide:database-zap", title: "迁移状态" },
      },
      {
        name: "OpsStorage",
        path: "/ops/storage",
        component: () => import("#/views/ops/storage/index.vue"),
        meta: { icon: "lucide:hard-drive", title: "存储状态" },
      },
    ],
  },
];

export default routes;
