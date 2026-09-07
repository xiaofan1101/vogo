import { requestClient } from '#/api/request';

export type NotificationChannel = 'email' | 'sms';
export type DeliveryStatus = 'cancelled' | 'failed' | 'queued' | 'sending' | 'sent' | 'unknown';
export interface ChannelConfiguration {
  channel: NotificationChannel;
  status: number;
  host: string;
  port: number;
  username: string;
  from: string;
  tlsMode: 'starttls' | 'tls';
  endpoint: string;
  hasSecret: boolean;
}
export interface DeliveryRecord {
  id: string;
  noticeId: string;
  title: string;
  userName: string;
  receiverMasked: string;
  channel: NotificationChannel;
  status: DeliveryStatus;
  attempts: number;
  error: string;
  createdAt: string;
  sentAt: string;
}
export interface NotificationTemplate {
  id: string;
  name: string;
  content: string;
  variables: string[];
}
export async function getNotificationChannelsApi() {
  return requestClient.get<{ items: ChannelConfiguration[] }>(
    '/admin/notification-center/channels',
  );
}
export async function saveNotificationChannelApi(
  data: Omit<ChannelConfiguration, 'hasSecret'> & { password?: string; token?: string },
) {
  return requestClient.post('/admin/notification-center/channels/save', data);
}
export async function getNotificationDeliveriesApi(params: {
  channel?: NotificationChannel;
  createdFrom?: string;
  createdTo?: string;
  keyword?: string;
  noticeId?: string;
  page: number;
  pageSize: number;
  status?: DeliveryStatus;
}) {
  return requestClient.get<{ items: DeliveryRecord[]; total: number }>(
    '/admin/notification-center/deliveries',
    { params },
  );
}
export async function retryNotificationDeliveryApi(id: string) {
  return requestClient.post('/admin/notification-center/deliveries/retry', { id });
}
export async function getNotificationTemplatesApi(keyword = '') {
  return requestClient.get<{ items: NotificationTemplate[] }>(
    '/admin/notification-center/sms-templates',
    { params: { keyword } },
  );
}
