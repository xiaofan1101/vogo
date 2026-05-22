import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:database",
      order: 7,
      title: "数据集成",
    },
    name: "DataIntegration",
    path: "/data-integration",
    redirect: "/data-integration/source",
    children: [
      {
        name: "DataIntegrationSource",
        path: "/data-integration/source",
        component: () => import("#/views/data-integration/source/index.vue"),
        meta: { icon: "lucide:database", title: "数据源" },
      },
      {
        name: "DataIntegrationClean",
        path: "/data-integration/clean",
        component: () => import("#/views/data-integration/clean/index.vue"),
        meta: { icon: "lucide:wand-sparkles", title: "数据清洗" },
      },
      {
        name: "DataIntegrationAgent",
        path: "/data-integration/agent",
        component: () => import("#/views/data-integration/agent/index.vue"),
        meta: { icon: "lucide:server", title: "执行节点" },
      },
      {
        name: "DataIntegrationFieldTemplate",
        path: "/data-integration/field-template",
        component: () => import("#/views/data-integration/field-template/index.vue"),
        meta: { icon: "lucide:braces", title: "字段模板" },
      },
    ],
  },
];

export default routes;
