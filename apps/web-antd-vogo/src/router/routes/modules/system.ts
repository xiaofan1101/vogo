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
        name: 'UserManagement',
        path: '/system/user',
        component: () => import('#/views/system/user/index.vue'),
        meta: { icon: 'lucide:users', title: 'navigation.UserManagement' },
      },
      {
        name: 'RoleManagement',
        path: '/system/role',
        component: () => import('#/views/system/role/index.vue'),
        meta: { icon: 'lucide:shield', title: 'navigation.RoleManagement' },
      },
      {
        name: 'AccountLockManagement',
        path: '/system/account-lock',
        component: () => import('#/views/system/account-lock/index.vue'),
        meta: { icon: 'lucide:lock-keyhole', title: 'navigation.AccountLockManagement' },
      },
      {
        name: 'MenuManagement',
        path: '/system/menu',
        component: () => import('#/views/system/menu/index.vue'),
        meta: { icon: 'lucide:list-tree', title: 'navigation.MenuManagement' },
      },
      {
        name: 'DeptManagement',
        path: '/system/dept',
        component: () => import('#/views/system/dept/index.vue'),
        meta: { icon: 'lucide:building-2', title: 'navigation.DeptManagement' },
      },
      {
        name: 'PostManagement',
        path: '/system/post',
        component: () => import('#/views/system/post/index.vue'),
        meta: { icon: 'lucide:briefcase', title: 'navigation.PostManagement' },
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
        name: 'AppConfigManagement',
        path: '/system/app-config',
        component: () => import('#/views/system/app-config/index.vue'),
        meta: { icon: 'lucide:settings-2', title: 'navigation.AppConfigManagement' },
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
        name: 'NoticeManagement',
        path: '/system/notice',
        component: () => import('#/views/system/notice/index.vue'),
        meta: { icon: 'lucide:bell', title: 'navigation.NoticeManagement' },
      },
      {
        name: 'SystemMigration',
        path: '/system/migration',
        component: () => import('#/views/system/migration/index.vue'),
        meta: { icon: 'lucide:database-zap', title: 'navigation.SystemMigration' },
      },
      {
        name: 'SystemStorage',
        path: '/system/storage',
        component: () => import('#/views/system/storage/index.vue'),
        meta: { icon: 'lucide:hard-drive', title: 'navigation.SystemStorage' },
      },
      {
        name: 'ExportTaskManagement',
        path: '/system/export-task',
        component: () => import('#/views/system/export-task/index.vue'),
        meta: { icon: 'lucide:download', title: 'navigation.ExportTaskManagement' },
      },
      {
        name: 'QueueManagement',
        path: '/system/queue',
        component: () => import('#/views/system/queue/index.vue'),
        meta: { icon: 'lucide:list-restart', title: 'navigation.QueueManagement' },
      },
    ],
  },
];

export default routes;
