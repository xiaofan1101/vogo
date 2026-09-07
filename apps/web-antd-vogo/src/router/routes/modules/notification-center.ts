import type { RouteRecordRaw } from 'vue-router';
const routes: RouteRecordRaw[] = [
  {
    name: 'NotificationCenter',
    path: '/notification-center',
    meta: { title: 'navigation.NotificationCenter', icon: 'lucide:bell', order: 11 },
    children: [
      {
        name: 'NotificationDeliveries',
        path: '/notification-center/deliveries',
        component: () => import('#/views/notification-center/index.vue'),
        meta: { title: 'navigation.NotificationDeliveries', icon: 'lucide:send' },
      },
      {
        name: 'NotificationChannels',
        path: '/notification-center/channels',
        component: () => import('#/views/notification-center/channels.vue'),
        meta: { title: 'navigation.NotificationChannels', icon: 'lucide:radio' },
      },
    ],
  },
];
export default routes;
