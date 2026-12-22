import type { BotConfigView } from '#/api/bot';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';

export const notificationChannels = [
  'inbox',
  'email',
  'sms',
  'feishu',
  'lark',
  'wecom',
  'dingtalk',
  'telegram',
  'webhook',
] as const;
export type NotificationChannel = (typeof notificationChannels)[number];
export type DeliveryStatus = 'cancelled' | 'failed' | 'queued' | 'sending' | 'sent' | 'unknown';
export const smsProviders = ['http', 'aliyun', 'tencent'] as const;
export type SmsProvider = (typeof smsProviders)[number];
export interface ChannelConfiguration {
  /** 渠道编号，还没配置时为 "0"。 */
  id: string;
  /** 企业聊天软件渠道的机器人配置，其他渠道为空。 */
  bot: BotConfigView | null;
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
  targetName: string;
  /** 短信服务商；其他渠道为空字符串。 */
  provider: '' | SmsProvider;
  /** 阿里云 AccessKey ID 或腾讯云 SecretId；对应密钥只返回 hasSecret。 */
  accessKeyId: string;
  /** 阿里云短信接入地址。 */
  apiHost: string;
  /** 腾讯云短信应用 SdkAppId。 */
  sdkAppId: string;
  /** 腾讯云地域。 */
  region: string;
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
export async function updateNotificationChannelApi(
  data: Omit<ChannelConfiguration, 'bot' | 'hasSecret' | 'id'> & {
    accessKeySecret?: string;
    clearSecret?: boolean;
    clearToken?: boolean;
    password?: string;
    secret?: string;
    token?: string;
  },
) {
  return requestClient.post('/admin/notification-center/channels/update', data);
}
/** 用表单里的邮件配置给当前账号自己的邮箱发一封真实邮件，不保存配置。 */
export async function testNotificationEmailApi(
  data: Pick<ChannelConfiguration, 'from' | 'host' | 'port' | 'tlsMode' | 'username'> & {
    password?: string;
  },
) {
  return requestClient.post<{
    /** 没有成功时的原因。 */
    reason: string;
    /** 收件邮箱，已脱敏。 */
    receiver: string;
    status: 'failed' | 'sent' | 'unknown';
  }>('/admin/notification-center/channels/test-email', data);
}
export async function getNotificationDeliveriesApi(
  params: {
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
    channel?: NotificationChannel;
    createdFrom?: string;
    createdTo?: string;
    keyword?: string;
    noticeId?: string;
    page: number;
    pageSize: number;
    status?: DeliveryStatus;
  } & ListOrder,
  options?: ListRequestOptions,
) {
  return requestClient.get<{ items: DeliveryRecord[]; total: number; totalCapped?: boolean }>(
    '/admin/notification-center/deliveries',
    { params, ...options },
  );
}
export async function retryNotificationDeliveryApi(ids: string[]) {
  return requestClient.post('/admin/notification-center/deliveries/retry', { ids });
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
export async function getMessageTemplatesApi(
  params: ListOrder & {
    keyword?: string;
    page: number;
    pageSize: number;
    status?: number;
  },
) {
  const data = await requestClient.get<{ items: MessageTemplate[] | null; total: number }>(
    '/admin/notification-center/templates',
    { params },
  );
  return { ...data, items: data.items ?? [] };
}
export function setMessageTemplateStatusApi(ids: string[], status: 1 | 2) {
  return requestClient.post('/admin/notification-center/templates/status', { ids, status });
}

export async function createMessageTemplateApi(data: CreatePayload<MessageTemplate>) {
  return requestClient.post('/admin/notification-center/templates/create', data);
}

export async function updateMessageTemplateApi(data: UpdatePayload<MessageTemplate>) {
  return requestClient.post('/admin/notification-center/templates/update', data);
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
  /** 企业聊天软件渠道会发到的地方。 */
  targets?: string[];
  /** 是否还会私信给公告的接收人。 */
  privateMessage?: boolean;
}
export async function getNotificationChannelOptionsApi() {
  const data = await requestClient.get<{ items: NotificationChannelOption[] | null }>(
    '/admin/notification-center/channel-options',
  );
  return { ...data, items: data.items ?? [] };
}
