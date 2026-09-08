import { requestClient } from '#/api/request';

export const notificationChannels = [
  'inbox',
  'email',
  'sms',
  'telegram',
  'lark',
  'wecom',
  'dingtalk',
  'webhook',
] as const;
export type NotificationChannel = (typeof notificationChannels)[number];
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
  hasEndpoint: boolean;
  hasSigningSecret: boolean;
  chatId: string;
  targetName: string;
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
  data: Omit<ChannelConfiguration, 'hasSecret'> & {
    clearSecret?: boolean;
    password?: string;
    secret?: string;
    token?: string;
  },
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

export interface MessageTemplate {
  id?: string;
  code: string;
  name: string;
  title: string;
  content: string;
  channels: NotificationChannel[];
  variables: string[];
  status: number;
  remark: string;
  updatedAt?: string;
}
export async function getMessageTemplatesApi(params: {
  keyword?: string;
  page: number;
  pageSize: number;
  status?: number;
}) {
  const data = await requestClient.get<{ items: MessageTemplate[] | null; total: number }>(
    '/admin/notification-center/templates',
    { params },
  );
  return { ...data, items: data.items ?? [] };
}
export async function saveMessageTemplateApi(data: MessageTemplate) {
  return requestClient.post('/admin/notification-center/templates/save', data);
}
export async function previewMessageTemplateApi(data: {
  content: string;
  title: string;
  variables: Record<string, string>;
}) {
  return requestClient.post<{ content: string; title: string }>(
    '/admin/notification-center/templates/preview',
    data,
  );
}
export async function simulateNotificationApi(data: {
  channel: NotificationChannel;
  content: string;
  outcome: string;
  title: string;
}) {
  return requestClient.post<{ mode: 'simulation'; request: string; status: DeliveryStatus }>(
    '/admin/notification-center/channels/simulate',
    data,
  );
}

export interface NotificationChannelOption {
  channel: NotificationChannel;
  status: number;
  targetName: string;
}
export async function getNotificationChannelOptionsApi() {
  const data = await requestClient.get<{ items: NotificationChannelOption[] | null }>(
    '/admin/notification-center/channel-options',
  );
  return { ...data, items: data.items ?? [] };
}
