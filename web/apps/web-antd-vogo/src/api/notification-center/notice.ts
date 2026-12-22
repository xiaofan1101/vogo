import type { DeliveryStatus, NotificationChannel } from './index';

import type { AuditInfo } from '#/api/core/audit';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';
import { readSessionEvents } from '#/api/session-stream';

import { InboxStreamError } from './inbox-stream';

/** 发布、保存和补发会给全部接收人写收件和投递记录，十几万人时要十几秒，不能用默认的 10 秒超时。 */
const PUBLISH_REQUEST_TIMEOUT = 120_000;

/** 收件箱改过之后调用：顶部铃铛和正在显示的「我的通知」页都会重新读取。 */
export function notifyInboxChanged() {
  window.dispatchEvent(new Event('vogo:inbox-changed'));
}
export namespace NoticeApi {
  /** 接收范围：全部用户、指定用户、指定部门（含下级）、指定角色。 */
  export type TargetType = 'all' | 'depts' | 'roles' | 'users';
  export interface DeliverySettings {
    channels: (
      | 'dingtalk'
      | 'email'
      | 'feishu'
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
    targetType: TargetType;
    targetIds: string[];
    status: number;
    remark: string;
    /** 首次发布时间，草稿为空。 */
    publishedAt: string;
    recipientCount: number;
    readCount: number;
    /** 外部渠道各投递状态的条数；看不了投递记录时为 null。 */
    deliveryCounts: null | Partial<Record<DeliveryStatus, number>>;
  }
  /** 发布或补发前的预览：接收人数和各外部渠道的发送量。 */
  export interface SendPreview {
    channels: {
      channel: NotificationChannel;
      sendCount: number;
      skippedCount: number;
      targets: string[];
      unreachableCount: number;
    }[];
    recipientCount: number;
  }
  export interface PublishPreviewParams {
    deliverySettings?: DeliverySettings;
    id?: string;
    targetIds?: string[];
    targetType?: TargetType;
  }
  export interface ListParams {
    createdFrom?: string;
    createdTo?: string;
    page?: number;
    pageSize?: number;
    title?: string;
    type?: number;
    targetType?: TargetType;
    targetIds?: string[];
    status?: number;
  }
  export interface InboxItem {
    sourceKind: 'announcement' | 'system' | 'task';
    id: string;
    noticeId: string;
    /** 流程消息的流程实例编号，其他消息为空。 */
    flowInstanceId: string;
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
    targetType: TargetType;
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
  return requestClient.post('/admin/notice/create', data, { timeout: PUBLISH_REQUEST_TIMEOUT });
}

/** 修改通知公告 */
export async function updateNoticeApi(data: UpdatePayload<NoticeApi.EditParams>) {
  return requestClient.post('/admin/notice/update', data, { timeout: PUBLISH_REQUEST_TIMEOUT });
}

/** 删除通知公告 */
export async function deleteNoticeApi(ids: string[]) {
  return requestClient.post('/admin/notice/delete', { ids });
}

/** 设置通知公告状态 */
export async function setNoticeStatusApi(ids: string[], status: number) {
  return requestClient.post(
    '/admin/notice/status',
    { ids, status },
    { timeout: PUBLISH_REQUEST_TIMEOUT },
  );
}

/** 预览发布的接收人数和发送量：传 id 时，没传的项取已保存的公告 */
export async function previewNoticePublishApi(data: NoticeApi.PublishPreviewParams) {
  return requestClient.post<NoticeApi.SendPreview>('/admin/notice/publish-preview', data);
}

/** 预览补发的发送量 */
export async function previewNoticeResendApi(id: string) {
  return requestClient.get<NoticeApi.SendPreview>('/admin/notice/resend-preview', {
    params: { id },
  });
}

/** 补发通知公告：只发还没发过、失败和已取消的外部渠道投递 */
export async function resendNoticeApi(id: string) {
  return requestClient.post<{ sendCount: number }>(
    '/admin/notice/resend',
    { id },
    { timeout: PUBLISH_REQUEST_TIMEOUT },
  );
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
  await readSessionEvents(
    '/admin/notice/inbox/stream',
    signal,
    (status) => new InboxStreamError(status),
    (event) => {
      if (event.includes('event: inbox')) onMessage();
      else if (event.includes('event: ready')) onReady?.();
    },
  );
}

export async function getInboxDetailApi(id: string) {
  return requestClient.get<{ item: NoticeApi.InboxItem }>('/admin/notice/inbox/detail', {
    params: { id },
  });
}
export async function markInboxReadBatchApi(ids: string[]) {
  return requestClient.post('/admin/notice/inbox/read-batch', { ids });
}
