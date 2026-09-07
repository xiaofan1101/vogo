import type { AuditInfo } from '#/api/core/audit';
import type { ListDateParams } from '#/api/core/list';

import { requestClient } from '#/api/request';

export namespace SmsApi {
  export interface LogListParams extends ListDateParams {
    phone?: string;
    status?: string;
    templateCode?: string;
    requestId?: string;
  }

  export interface VariableListParams extends ListDateParams {
    keyword?: string;
    status?: number;
    example?: string;
  }

  export interface TemplateListParams extends ListDateParams {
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

  export interface VariableItem extends AuditInfo {
    id: string;
    code: string;
    name: string;
    example: string;
    status: number;
    remark: string;
  }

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

export function saveSmsTemplateApi(data: Partial<SmsApi.TemplateItem>) {
  return requestClient.post<{ id: string }>('/admin/sms/template/save', data);
}

export function deleteSmsTemplateApi(ids: string[]) {
  return requestClient.post('/admin/sms/template/delete', { ids });
}

export function setSmsTemplateStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/sms/template/status', { ids, status });
}

export function getSmsVariableListApi(params: SmsApi.VariableListParams) {
  return requestClient.get<{ items: SmsApi.VariableItem[]; total: number }>(
    '/admin/sms/variable/list',
    { params },
  );
}

export function saveSmsVariableApi(data: Partial<SmsApi.VariableItem>) {
  return requestClient.post<{ id: string }>('/admin/sms/variable/save', data);
}

export function deleteSmsVariableApi(ids: string[]) {
  return requestClient.post('/admin/sms/variable/delete', { ids });
}

export function setSmsVariableStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/sms/variable/status', { ids, status });
}

export function previewSmsApi(templateId: string, variables: Record<string, string>) {
  return requestClient.post<{ content: string; variables: string[] }>('/admin/sms/preview', {
    templateId,
    variables,
  });
}

export function sendSmsApi(
  templateId: string,
  requestId: string,
  phone: string,
  variables: Record<string, string>,
) {
  return requestClient.post<{ logId: string; status: string }>('/admin/sms/send', {
    phone,
    requestId,
    templateId,
    variables,
  });
}

export function getSmsLogListApi(params: SmsApi.LogListParams) {
  return requestClient.get<{ items: SmsApi.LogItem[]; total: number }>('/admin/sms/log/list', {
    params,
  });
}
