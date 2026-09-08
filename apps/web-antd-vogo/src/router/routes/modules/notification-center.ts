import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    name: 'NotificationCenter',
    path: '/notification-center',
    redirect: '/notification-center/inbox',
    meta: { title: 'navigation.NotificationCenter', icon: 'lucide:bell', order: 11 },
    children: [
      {
        name: 'NotificationInbox',
        path: '/notification-center/inbox',
        component: () => import('#/views/notification-center/inbox.vue'),
        meta: { title: 'navigation.NotificationInbox', icon: 'lucide:inbox' },
      },
      {
        name: 'NoticeManagement',
        path: '/notification-center/publish',
        component: () => import('#/views/notification-center/publish.vue'),
        meta: { title: 'navigation.NoticeManagement', icon: 'lucide:send' },
      },
      {
        name: 'NotificationTemplateCenter',
        path: '/notification-center/templates',
        meta: { title: 'navigation.NotificationTemplateCenter', icon: 'lucide:files' },
        redirect: '/notification-center/templates/message',
        children: [
          {
            name: 'NotificationTemplates',
            path: '/notification-center/templates/message',
            component: () => import('#/views/notification-center/templates.vue'),
            meta: { title: 'navigation.NotificationTemplates', icon: 'lucide:file-text' },
          },
          {
            name: 'SmsTemplate',
            path: '/notification-center/templates/sms',
            component: () => import('#/views/notification-center/sms-template.vue'),
            meta: { title: 'navigation.SmsTemplate', icon: 'lucide:message-square-text' },
          },
          {
            name: 'SmsVariable',
            path: '/notification-center/templates/variables',
            component: () => import('#/views/notification-center/sms-variable.vue'),
            meta: { title: 'navigation.SmsVariable', icon: 'lucide:braces' },
          },
        ],
      },
      {
        name: 'NotificationChannels',
        path: '/notification-center/channels',
        component: () => import('#/views/notification-center/channels.vue'),
        meta: { title: 'navigation.NotificationChannels', icon: 'lucide:radio' },
      },
      {
        name: 'NotificationDeliveryCenter',
        path: '/notification-center/deliveries',
        meta: { title: 'navigation.NotificationDeliveryCenter', icon: 'lucide:history' },
        redirect: '/notification-center/deliveries/notifications',
        children: [
          {
            name: 'NotificationDeliveries',
            path: '/notification-center/deliveries/notifications',
            component: () => import('#/views/notification-center/index.vue'),
            meta: { title: 'navigation.NotificationDeliveries', icon: 'lucide:send' },
          },
          {
            name: 'SmsLog',
            path: '/notification-center/deliveries/sms',
            component: () => import('#/views/notification-center/sms-log.vue'),
            meta: { title: 'navigation.SmsLog', icon: 'lucide:history' },
          },
        ],
      },
    ],
  },
];
export default routes;
