import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:newspaper",
      order: 13,
      title: "内容管理",
    },
    name: "Content",
    path: "/cms",
    children: [
      {
        name: "CmsCategory",
        path: "/cms/category",
        component: () => import("#/views/cms/category/index.vue"),
        meta: { icon: "lucide:folder-tree", title: "内容分类" },
      },
      {
        name: "CmsArticle",
        path: "/cms/article",
        component: () => import("#/views/cms/article/index.vue"),
        meta: { icon: "lucide:file-text", title: "文章管理" },
      },
      {
        name: "CmsBlock",
        path: "/cms/block",
        component: () => import("#/views/cms/block/index.vue"),
        meta: { icon: "lucide:layout-template", title: "页面区块" },
      },
    ],
  },
];

export default routes;
