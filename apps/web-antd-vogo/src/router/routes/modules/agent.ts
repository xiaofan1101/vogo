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
    redirect: "/agent/node",
    children: [
      {
        name: "AgentNode",
        path: "/agent/node",
        component: () => import("#/views/agent/node/index.vue"),
        meta: { icon: "lucide:server", title: "节点管理" },
      },
    ],
  },
];

export default routes;
