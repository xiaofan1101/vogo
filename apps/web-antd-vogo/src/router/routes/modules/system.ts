import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:settings',
      order: 1,
      title: 'navigation.System',
    },
    name: 'System',
    path: '/system',
    children: [
      {
        name: 'RoleManagement',
        path: '/system/role',
        component: () => import('#/views/system/role/index.vue'),
        meta: { icon: 'lucide:shield', title: 'navigation.RoleManagement' },
      },
      {
        name: 'MenuManagement',
        path: '/system/menu',
        component: () => import('#/views/system/menu/index.vue'),
        meta: { icon: 'lucide:list-tree', title: 'navigation.MenuManagement' },
      },
      {
        name: 'DictManagement',
        path: '/system/dict',
        component: () => import('#/views/system/dict/index.vue'),
        meta: { icon: 'lucide:book-open', title: 'navigation.DictManagement' },
      },
      {
        name: 'ConfigManagement',
        path: '/system/config',
        component: () => import('#/views/system/config/index.vue'),
        meta: { icon: 'lucide:sliders-horizontal', title: 'navigation.ConfigManagement' },
      },
      {
        name: 'AttachmentManagement',
        path: '/system/attachment',
        component: () => import('#/views/system/attachment/index.vue'),
        meta: { icon: 'lucide:paperclip', title: 'navigation.AttachmentManagement' },
      },
      {
        name: 'CronManagement',
        path: '/system/cron',
        component: () => import('#/views/system/cron/index.vue'),
        meta: { icon: 'lucide:clock', title: 'navigation.CronManagement' },
      },
      {
        name: 'ExportTaskManagement',
        path: '/system/export-task',
        component: () => import('#/views/system/export-task/index.vue'),
        meta: { icon: 'lucide:download', title: 'navigation.ExportTaskManagement' },
      },
      {
        name: 'StorageConfigManagement',
        path: '/system/storage-config',
        component: () => import('#/views/system/storage-config/index.vue'),
        meta: { icon: 'lucide:hard-drive', title: 'navigation.StorageConfigManagement' },
      },
      {
        name: 'MySubscription',
        path: '/system/subscription',
        component: () => import('#/views/system/subscription/index.vue'),
        meta: { icon: 'lucide:badge-check', title: 'navigation.MySubscription' },
      },
      {
        name: 'TenantDataExport',
        path: '/system/data-export',
        component: () => import('#/views/system/data-export/index.vue'),
        meta: { icon: 'lucide:database-backup', title: 'navigation.TenantDataExport' },
      },
      {
        name: 'QueueManagement',
        path: '/system/queue',
        component: () => import('#/views/system/queue/index.vue'),
        meta: { icon: 'lucide:list-restart', title: 'navigation.QueueManagement' },
      },
      {
        name: 'LogForward',
        path: '/system/log-forward',
        component: () => import('#/views/system/log-forward/index.vue'),
        meta: { icon: 'lucide:send', title: 'navigation.LogForward' },
      },
    ],
  },
];

export default routes;
