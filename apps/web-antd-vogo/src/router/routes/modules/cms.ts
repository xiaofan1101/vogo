import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:newspaper',
      order: 5,
      title: 'navigation.Content',
    },
    name: 'Content',
    path: '/cms',
    children: [
      {
        name: 'CmsCategory',
        path: '/cms/category',
        component: () => import('#/views/cms/category/index.vue'),
        meta: { icon: 'lucide:folder-tree', title: 'navigation.CmsCategory' },
      },
      {
        name: 'CmsArticle',
        path: '/cms/article',
        component: () => import('#/views/cms/article/index.vue'),
        meta: { icon: 'lucide:file-text', title: 'navigation.CmsArticle' },
      },
      {
        name: 'CmsPage',
        path: '/cms/page',
        component: () => import('#/views/cms/page/index.vue'),
        meta: { icon: 'lucide:panels-top-left', title: 'navigation.CmsPage' },
      },
      {
        name: 'CmsBlock',
        path: '/cms/block',
        component: () => import('#/views/cms/block/index.vue'),
        meta: { icon: 'lucide:layout-template', title: 'navigation.CmsBlock' },
      },
      {
        name: 'CmsDocument',
        path: '/cms/docs',
        component: () => import('#/views/cms/docs/index.vue'),
        meta: { icon: 'lucide:notebook-text', title: 'navigation.CmsDocument' },
      },
    ],
  },
];

export default routes;
