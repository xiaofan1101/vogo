import type { RouteRecordRaw } from 'vue-router';

const routes: RouteRecordRaw[] = [
  {
    meta: { icon: 'lucide:message-square-text', order: 7, title: 'navigation.Sms' },
    name: 'Sms',
    path: '/sms',
    children: [
      {
        name: 'SmsTemplate',
        path: '/sms/template',
        component: () => import('#/views/sms/template/index.vue'),
        meta: { icon: 'lucide:file-text', title: 'navigation.SmsTemplate' },
      },
      {
        name: 'SmsVariable',
        path: '/sms/variable',
        component: () => import('#/views/sms/variable/index.vue'),
        meta: { icon: 'lucide:braces', title: 'navigation.SmsVariable' },
      },
      {
        name: 'SmsLog',
        path: '/sms/log',
        component: () => import('#/views/sms/log/index.vue'),
        meta: { icon: 'lucide:history', title: 'navigation.SmsLog' },
      },
    ],
  },
];

export default routes;
