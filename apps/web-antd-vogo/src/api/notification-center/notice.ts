import type { AuditInfo } from '#/api/core/audit';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { preferences } from '@vben/preferences';
import { useAccessStore } from '@vben/stores';

import { apiBaseURL, requestClient } from '#/api/request';

import { InboxStreamError } from './inbox-stream';

export function notifyInboxChanged() {
  window.dispatchEvent(new Event('vogo:inbox-changed'));
}
export namespace NoticeApi {
  export interface DeliverySettings {
    channels: (
      | 'dingtalk'
      | 'email'
      | 'inbox'
      | 'lark'
      | 'sms'
      | 'telegram'
      | 'webhook'
      | 'wecom'
    )[];
    smsTemplateId?: string;
    smsVariables: Record<string, string>;
  }

  export interface Item extends AuditInfo {
    sourceKind?: string;
    deliverySettings?: DeliverySettings;
    id: string;
    title: string;
    content: string;
    type: number;
    targetType: 'all' | 'users';
    targetIds: string[];
    status: number;
    remark: string;
  }
  export interface ListParams {
    createdFrom?: string;
    createdTo?: string;
    page?: number;
    pageSize?: number;
    title?: string;
    type?: number;
    targetType?: 'all' | 'users';
    targetIds?: string[];
    status?: number;
  }
  export interface InboxItem {
    sourceKind: 'announcement' | 'system' | 'task';
    id: string;
    noticeId: string;
    title: string;
    content: string;
    type: number;
    isRead: boolean;
    createdAt: string;
  }
  export interface EditParams {
    deliverySettings?: DeliverySettings;
    id?: string;
    title: string;
    content: string;
    type?: number;
    targetType: 'all' | 'users';
    targetIds: string[];
    status?: number;
    remark?: string;
  }
}

/** 获取通知公告列表 */
export async function getNoticeListApi(params: NoticeApi.ListParams) {
  return requestClient.get<{ items: NoticeApi.Item[]; total: number }>('/admin/notice/list', {
    params,
  });
}

/** 新增通知公告 */
export async function createNoticeApi(data: CreatePayload<NoticeApi.EditParams>) {
  return requestClient.post('/admin/notice/create', data);
}

/** 修改通知公告 */
export async function updateNoticeApi(data: UpdatePayload<NoticeApi.EditParams>) {
  return requestClient.post('/admin/notice/update', data);
}

/** 删除通知公告 */
export async function deleteNoticeApi(ids: string[]) {
  return requestClient.post('/admin/notice/delete', { ids });
}

/** 设置通知公告状态 */
export async function setNoticeStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/notice/status', { ids, status });
}

export async function getInboxApi(
  params: {
    createdFrom?: string;
    createdTo?: string;
    keyword?: string;
    page?: number;
    pageSize?: number;
    sourceKind?: string;
    unreadOnly?: boolean;
  } = {},
) {
  return requestClient.get<{
    items: NoticeApi.InboxItem[];
    total: number;
    unreadCount: number;
  }>('/admin/notice/inbox', { params });
}

export async function markInboxReadApi(id: string) {
  return requestClient.post('/admin/notice/inbox/read', { id });
}

export async function markAllInboxReadApi() {
  return requestClient.post('/admin/notice/inbox/read-all');
}

export async function dismissInboxItemApi(ids: string[]) {
  return requestClient.post('/admin/notice/inbox/dismiss', { ids });
}

export async function clearInboxApi() {
  return requestClient.post('/admin/notice/inbox/clear');
}

/**
 * 订阅收件箱推送，直到连接结束或 signal 中止。连接建立后服务端先发 ready 事件，之后每次收件箱变化发 inbox 事件。
 * 连接被拒绝时抛出带 HTTP 状态码的 InboxStreamError，由调用方决定是否重连。
 */
export async function subscribeInboxApi(
  onMessage: () => void,
  signal: AbortSignal,
  onReady?: () => void,
): Promise<void> {
  const accessStore = useAccessStore();
  const response = await fetch(`${apiBaseURL}/admin/notice/inbox/stream`, {
    headers: {
      Accept: 'text/event-stream',
      'Accept-Language': preferences.app.locale,
      Authorization: `Bearer ${accessStore.accessToken || ''}`,
    },
    signal,
  });
  if (!response.ok || !response.body) {
    throw new InboxStreamError(response.status);
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  while (!signal.aborted) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const events = buffer.split('\n\n');
    buffer = events.pop() || '';
    for (const event of events) {
      if (event.includes('event: inbox')) onMessage();
      else if (event.includes('event: ready')) onReady?.();
    }
  }
}

export async function getInboxDetailApi(id: string) {
  return requestClient.get<{ item: NoticeApi.InboxItem }>('/admin/notice/inbox/detail', {
    params: { id },
  });
}
export async function markInboxReadBatchApi(ids: string[]) {
  return requestClient.post('/admin/notice/inbox/read-batch', { ids });
}
