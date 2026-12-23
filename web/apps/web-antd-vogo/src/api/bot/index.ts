import type { AuditInfo } from '#/api/core/audit';
import type { ListRequestOptions } from '#/api/request';

import { EXTERNAL_REQUEST_TIMEOUT } from '#/api/external-request';
import { requestClient } from '#/api/request';

/** 机器人平台，编码与后端一致。飞书和 Lark 的应用互相独立。 */
export const botPlatforms = ['feishu', 'lark', 'wecom', 'dingtalk', 'telegram'] as const;
export type BotPlatform = (typeof botPlatforms)[number];

/** 登记过机器人配置的模块；公共接口按它检查权限。 */
export type BotOwner = 'alert' | 'flow' | 'notification';

export interface BotGroup {
  id: string;
  name: string;
}

/** 后端返回的机器人配置：密钥和地址只说明有没有填。 */
export interface BotConfigView {
  platform: BotPlatform;
  webhook: { enabled: boolean; hasSecret: boolean; hasUrl: boolean };
  app: {
    agentId: string;
    appId: string;
    corpId: string;
    enabled: boolean;
    groups: BotGroup[];
    hasSecret: boolean;
    identitySourceId: string;
    privateMessage: boolean;
    robotCode: string;
  };
}

/** 提交给后端的机器人配置：密钥和地址留空表示沿用已保存的值。 */
export interface BotConfigForm {
  platform: BotPlatform;
  webhook: { enabled: boolean; secret: string; webhookUrl: string };
  app: {
    agentId: string;
    appId: string;
    corpId: string;
    enabled: boolean;
    groups: BotGroup[];
    identitySourceId: string;
    privateMessage: boolean;
    robotCode: string;
    secret: string;
  };
}

/** 配置表单里的操作：表单属于哪个模块的哪条配置（新增时编号为 0），以及当前填写的内容。 */
export interface BotToolTarget {
  config: BotConfigForm;
  configId: string;
  owner: BotOwner;
}

export type BotBindStatus = 'connecting' | 'expired' | 'failed' | 'found' | 'waiting';

export interface BotTestResult {
  name: string;
  reason: string;
  status: 'failed' | 'retry' | 'sent' | 'unknown';
}

const configUrl = '/admin/bot/config';

export function checkBotApi(data: BotToolTarget) {
  return requestClient.post(`${configUrl}/check`, data, { timeout: EXTERNAL_REQUEST_TIMEOUT });
}
export function getBotGroupsApi(data: BotToolTarget) {
  return requestClient.post<{ items: BotGroup[] }>(`${configUrl}/groups`, data, {
    timeout: EXTERNAL_REQUEST_TIMEOUT,
  });
}
export function createBotGroupApi(data: BotToolTarget & { name: string; userIds: string[] }) {
  return requestClient.post<{ group: BotGroup; skipped: number }>(
    `${configUrl}/create-group`,
    data,
    { timeout: EXTERNAL_REQUEST_TIMEOUT },
  );
}
export function testBotApi(data: BotToolTarget) {
  return requestClient.post<{ items: BotTestResult[] }>(`${configUrl}/test`, data, {
    timeout: EXTERNAL_REQUEST_TIMEOUT,
  });
}
export function resetBotLookupsApi(data: BotToolTarget) {
  return requestClient.post(`${configUrl}/reset-lookups`, data);
}
export function startBotBindApi(data: BotToolTarget) {
  return requestClient.post<{ code: string; expiresAt: string; id: string }>(
    `${configUrl}/bind-group`,
    data,
    { timeout: EXTERNAL_REQUEST_TIMEOUT },
  );
}
export function getBotBindStatusApi(id: string) {
  return requestClient.get<{
    group: BotGroup;
    reason: string;
    sender: string;
    status: BotBindStatus;
  }>(`${configUrl}/bind-status`, { params: { id } });
}
export function cancelBotBindApi(id: string) {
  return requestClient.post(`${configUrl}/cancel-bind`, { id });
}

export type BotMessageStatus = 'cancelled' | 'failed' | 'queued' | 'sending' | 'sent';

export interface BotMessage {
  attempts: number;
  createdAt: string;
  error: string;
  id: string;
  platform: BotPlatform;
  receiverName: string;
  scheduledAt: string;
  sentAt: string;
  sourceKind: string;
  status: BotMessageStatus;
  targetKind: 'group' | 'user' | 'webhook';
  title: string;
}

export function getBotMessagesApi(
  params: {
    createdFrom?: string;
    createdTo?: string;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
    page: number;
    pageSize: number;
    platform?: BotPlatform;
    status?: BotMessageStatus;
  },
  options?: ListRequestOptions,
) {
  return requestClient.get<{ items: BotMessage[]; total: number; totalCapped?: boolean }>(
    '/admin/bot/message/list',
    { params, ...options },
  );
}
export function retryBotMessagesApi(ids: string[]) {
  return requestClient.post('/admin/bot/message/retry', { ids });
}

export interface AlertBot extends AuditInfo {
  config: BotConfigView;
  id: string;
  name: string;
  remark: string;
  status: number;
}

export interface AlertBotOption {
  /** 启用了机器人应用，选了它才能私信。 */
  hasApp: boolean;
  id: string;
  name: string;
  platform: BotPlatform;
  status: number;
}

export interface AlertBotSave {
  config: BotConfigForm;
  name: string;
  remark: string;
  status: number;
}

const alertUrl = '/admin/alert/bot';

export function getAlertBotsApi() {
  return requestClient.get<{ items: AlertBot[]; total: number }>(`${alertUrl}/list`);
}
export function getAlertBotOptionsApi() {
  return requestClient.get<{ items: AlertBotOption[] }>(`${alertUrl}/options`);
}
export function createAlertBotApi(data: AlertBotSave) {
  return requestClient.post<{ id: string }>(`${alertUrl}/create`, data);
}
export function updateAlertBotApi(data: AlertBotSave & { id: string }) {
  return requestClient.post(`${alertUrl}/update`, data);
}
export function setAlertBotStatusApi(ids: string[], status: number) {
  return requestClient.post(`${alertUrl}/status`, { ids, status });
}
export function deleteAlertBotApi(ids: string[]) {
  return requestClient.post(`${alertUrl}/delete`, { ids });
}

export function getFlowBotApi() {
  return requestClient.get<{
    /** 私信里「查看流程」链接用的后台地址，没有时私信不带链接。 */
    adminOrigin: string;
    config: BotConfigView | null;
    id: string;
    status: number;
  }>('/admin/flow-center/bot');
}
export function updateFlowBotApi(data: { config: BotConfigForm; status: number }) {
  return requestClient.post('/admin/flow-center/bot/update', data);
}
export function updateNotificationBotChannelApi(data: { config: BotConfigForm; status: number }) {
  return requestClient.post('/admin/notification-center/channels/update-bot', data);
}
