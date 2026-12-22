import type { SmsApi } from '#/api/notification-center/sms';

/** 一次手动发短信的内容：内容相同才算同一次发送。 */
export interface SmsSendContent {
  phone: string;
  templateId: string;
  variables: Record<string, string>;
}

interface UnsettledRequest {
  /** 已经提示过操作人结果待确认。 */
  isReportedUnknown: boolean;
  requestId: string;
}

export interface SmsRequestIds {
  next: (content: SmsSendContent) => string;
  record: (content: SmsSendContent, status: SmsApi.SendStatus) => void;
  reopen: () => void;
}

/**
 * 决定每次点「发送」用哪个请求标识。后端按标识去重：用过的标识只返回那一次的结果，不会再发。
 * 同样的内容上次还没有明确结果时沿用原标识，避免重复发送和计费；结果明确或内容变了就用新标识。
 */
export function createSmsRequestIds(): SmsRequestIds {
  const unsettled = new Map<string, UnsettledRequest>();
  return {
    next(content) {
      const key = JSON.stringify(content);
      const requestId = unsettled.get(key)?.requestId ?? crypto.randomUUID();
      unsettled.set(key, { isReportedUnknown: false, requestId });
      return requestId;
    },
    record(content, status) {
      const key = JSON.stringify(content);
      const request = unsettled.get(key);
      if (!request) return;
      if (status === 'sent' || status === 'failed') unsettled.delete(key);
      else unsettled.set(key, { ...request, isReportedUnknown: status === 'unknown' });
    },
    /** 重新打开弹窗：提示过待确认的，再发视为核对后的主动重发；从没收到结果的仍沿用原标识。 */
    reopen() {
      for (const [key, request] of unsettled) {
        if (request.isReportedUnknown) unsettled.delete(key);
      }
    },
  };
}
