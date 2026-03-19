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
      {
        name: "OperLogManagement",
        path: "/monitor/oper-log",
        component: () => import("#/views/system/oper-log/index.vue"),
        meta: { icon: "lucide:file-text", title: "操作日志" },
      },
      {
        name: "LoginLogManagement",
        path: "/monitor/login-log",
        component: () => import("#/views/system/login-log/index.vue"),
        meta: { icon: "lucide:log-in", title: "登录日志" },
      },
    ],
  },
];

export default routes;
