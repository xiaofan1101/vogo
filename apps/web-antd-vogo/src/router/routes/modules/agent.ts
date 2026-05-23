import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:server-cog",
      order: 9,
      title: "Agent 管理",
    },
    name: "AgentManagement",
    path: "/agent",
    redirect: "/agent/workbench",
    children: [
      {
        name: "AgentWorkbench",
        path: "/agent/workbench",
        component: () => import("#/views/agent/workbench/index.vue"),
        meta: { icon: "lucide:monitor-cog", title: "工作台" },
      },
    ],
  },
];

export default routes;
