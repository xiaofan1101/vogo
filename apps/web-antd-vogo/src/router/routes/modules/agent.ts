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
      {
        name: "AgentNode",
        path: "/agent/node",
        component: () => import("#/views/agent/node/index.vue"),
        meta: { icon: "lucide:server", title: "节点管理" },
      },
      {
        name: "AgentTask",
        path: "/agent/task",
        component: () => import("#/views/agent/task/index.vue"),
        meta: { icon: "lucide:list-checks", title: "运行任务" },
      },
      {
        name: "AgentShard",
        path: "/agent/shard",
        component: () => import("#/views/agent/shard/index.vue"),
        meta: { icon: "lucide:git-branch", title: "执行分片" },
      },
      {
        name: "AgentField",
        path: "/agent/field",
        component: () => import("#/views/agent/field/index.vue"),
        meta: { icon: "lucide:braces", title: "采集字段" },
      },
    ],
  },
];

export default routes;
