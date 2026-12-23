import type { AuditInfo } from '#/api/core/audit';
import type { ListDateParams, ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';
import type { ListRequestOptions } from '#/api/request';

import { EXTERNAL_REQUEST_TIMEOUT } from '#/api/external-request';
import { requestClient } from '#/api/request';

export namespace SmsApi {
  export interface LogListParams extends ListDateParams, ListOrder {
    phone?: string;
    status?: string;
    templateCode?: string;
    requestId?: string;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
  }

  export interface TemplateListParams extends ListDateParams, ListOrder {
    keyword?: string;
    status?: number;
    signature?: string;
    providerTemplateId?: string;
  }

  export interface TemplateItem extends AuditInfo {
    id: string;
    code: string;
    name: string;
    content: string;
    providerTemplateId: string;
    signature: string;
    status: number;
    remark: string;
  }

  /** sending、unknown 表示还不能确定短信有没有发出。 */
  export type SendStatus = 'failed' | 'sending' | 'sent' | 'unknown';

  export interface LogItem {
    id: string;
    requestId: string;
    templateId: string;
    templateCode: string;
    phoneMasked: string;
    templateSnapshot: string;
    variables: Record<string, string>;
    provider: string;
    providerMessageId: string;
    status: string;
    error: string;
    sentAt: string;
    createdAt: string;
  }
}

export function getSmsTemplateListApi(params: SmsApi.TemplateListParams) {
  return requestClient.get<{ items: SmsApi.TemplateItem[]; total: number }>(
    '/admin/sms/template/list',
    { params },
  );
}

export function createSmsTemplateApi(data: CreatePayload<Partial<SmsApi.TemplateItem>>) {
  return requestClient.post<{ id: string }>('/admin/sms/template/create', data);
}

export function updateSmsTemplateApi(data: UpdatePayload<Partial<SmsApi.TemplateItem>>) {
  return requestClient.post<{ id: string }>('/admin/sms/template/update', data);
}

export function deleteSmsTemplateApi(ids: string[]) {
  return requestClient.post('/admin/sms/template/delete', { ids });
}

export function setSmsTemplateStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/sms/template/status', { ids, status });
}

/** 变量可以不填全：没填的在 content 里显示成 [变量名]；返回的 variables 是要填写的变量，按正文里出现的顺序。 */
export function previewSmsApi(templateId: string, variables: Record<string, string>) {
  return requestClient.post<{ content: string; variables: string[] }>('/admin/sms/preview', {
    templateId,
    variables,
  });
}

/** 短信交给服务商之后的结果都在 status 里；报错表示没有发送，或没有拿到结果。 */
export function sendSmsApi(
  templateId: string,
  requestId: string,
  phone: string,
  variables: Record<string, string>,
) {
  return requestClient.post<{ logId: string; status: SmsApi.SendStatus }>(
    '/admin/sms/send',
    {
      phone,
      requestId,
      templateId,
      variables,
    },
    { timeout: EXTERNAL_REQUEST_TIMEOUT },
  );
}

export function getSmsLogListApi(params: SmsApi.LogListParams, options?: ListRequestOptions) {
  return requestClient.get<{ items: SmsApi.LogItem[]; total: number; totalCapped?: boolean }>(
    '/admin/sms/log/list',
    { params, ...options },
  );
}
