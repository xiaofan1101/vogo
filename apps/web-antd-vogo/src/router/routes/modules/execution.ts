import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:server-cog",
      order: 9,
      title: "执行中心",
    },
    name: "ExecutionCenter",
    path: "/execution",
    redirect: "/execution/agent",
    children: [
      {
        name: "ExecutionAgent",
        path: "/execution/agent",
        component: () => import("#/views/execution/agent/index.vue"),
        meta: { icon: "lucide:server", title: "执行节点" },
      },
    ],
  },
];

export default routes;
