import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:activity",
      order: 20,
      title: "系统监控",
    },
    name: "Monitor",
    path: "/monitor",
    children: [
      {
        name: "OnlineUser",
        path: "/monitor/online",
        component: () => import("#/views/monitor/online/index.vue"),
        meta: { icon: "lucide:users", title: "在线用户" },
      },
      {
        name: "ServerMonitor",
        path: "/monitor/server",
        component: () => import("#/views/monitor/server/index.vue"),
        meta: { icon: "lucide:server", title: "服务监控" },
      },
    ],
  },
];

export default routes;
