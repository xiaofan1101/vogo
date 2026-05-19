import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:code",
      order: 30,
      title: "开发工具",
    },
    name: "DevTools",
    path: "/dev",
    children: [
      {
        name: "CodeGenerator",
        path: "/dev/gen",
        component: () => import("#/views/dev/gen/index.vue"),
        meta: { icon: "lucide:file-code", title: "代码生成" },
      },
      {
        name: "VisualCodeGenerator",
        path: "/dev/gen/visual",
        component: () => import("#/views/dev/gen/visual.vue"),
        meta: { icon: "lucide:blocks", title: "可视化代码生成" },
      },
      {
        name: "GenConfig",
        path: "/dev/gen/config/:id",
        component: () => import("#/views/dev/gen/config.vue"),
        meta: {
          activePath: "/dev/gen",
          hideInMenu: true,
          title: "生成配置",
        },
      },
    ],
  },
];

export default routes;
