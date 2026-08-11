import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:settings',
      order: 1,
      title: '系统管理',
    },
    name: 'System',
    path: '/system',
    children: [
      {
        name: 'UserManagement',
        path: '/system/user',
        component: () => import('#/views/system/user/index.vue'),
        meta: { icon: 'lucide:users', title: '用户管理' },
      },
      {
        name: 'RoleManagement',
        path: '/system/role',
        component: () => import('#/views/system/role/index.vue'),
        meta: { icon: 'lucide:shield', title: '角色管理' },
      },
      {
        name: 'AccountLockManagement',
        path: '/system/account-lock',
        component: () => import('#/views/system/account-lock/index.vue'),
        meta: { icon: 'lucide:lock-keyhole', title: '账号锁定' },
      },
      {
        name: 'MenuManagement',
        path: '/system/menu',
        component: () => import('#/views/system/menu/index.vue'),
        meta: { icon: 'lucide:list-tree', title: '菜单管理' },
      },
      {
        name: 'DeptManagement',
        path: '/system/dept',
        component: () => import('#/views/system/dept/index.vue'),
        meta: { icon: 'lucide:building-2', title: '部门管理' },
      },
      {
        name: 'PostManagement',
        path: '/system/post',
        component: () => import('#/views/system/post/index.vue'),
        meta: { icon: 'lucide:briefcase', title: '岗位管理' },
      },
      {
        name: 'DictManagement',
        path: '/system/dict',
        component: () => import('#/views/system/dict/index.vue'),
        meta: { icon: 'lucide:book-open', title: '字典管理' },
      },
      {
        name: 'ConfigManagement',
        path: '/system/config',
        component: () => import('#/views/system/config/index.vue'),
        meta: { icon: 'lucide:sliders-horizontal', title: '系统配置' },
      },
      {
        name: 'AppConfigManagement',
        path: '/system/app-config',
        component: () => import('#/views/system/app-config/index.vue'),
        meta: { icon: 'lucide:settings-2', title: '应用配置' },
      },
      {
        name: 'AttachmentManagement',
        path: '/system/attachment',
        component: () => import('#/views/system/attachment/index.vue'),
        meta: { icon: 'lucide:paperclip', title: '文件管理' },
      },
      {
        name: 'AppManagement',
        path: '/system/app',
        component: () => import('#/views/system/app/index.vue'),
        meta: { icon: 'lucide:app-window', title: '应用管理' },
      },
      {
        name: 'CronManagement',
        path: '/system/cron',
        component: () => import('#/views/system/cron/index.vue'),
        meta: { icon: 'lucide:clock', title: '定时任务' },
      },
      {
        name: 'NoticeManagement',
        path: '/system/notice',
        component: () => import('#/views/system/notice/index.vue'),
        meta: { icon: 'lucide:bell', title: '通知公告' },
      },
      {
        name: 'SystemCronLog',
        path: '/system/cron-log',
        component: () => import('#/views/system/cron-log/index.vue'),
        meta: { icon: 'lucide:scroll-text', title: '任务日志' },
      },
      {
        name: 'SystemMigration',
        path: '/system/migration',
        component: () => import('#/views/system/migration/index.vue'),
        meta: { icon: 'lucide:database-zap', title: '迁移状态' },
      },
      {
        name: 'SystemStorage',
        path: '/system/storage',
        component: () => import('#/views/system/storage/index.vue'),
        meta: { icon: 'lucide:hard-drive', title: '存储状态' },
      },
    ],
  },
];

export default routes;
