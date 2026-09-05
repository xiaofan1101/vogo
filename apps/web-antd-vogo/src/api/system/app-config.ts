import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace AppConfigApi {
  export interface Item extends AuditInfo {
    configKey: string;
    configValue: string;
    id: string;
    remark: string;
    sort: number;
    status: number;
    valueType: string;
  }

  export interface ListParams {
    configKey?: string;
    page?: number;
    pageSize?: number;
  }

  export interface EditParams {
    configKey: string;
    configValue: string;
    id?: string;
    remark?: string;
    sort?: number;
    status?: number;
    valueType?: string;
  }
}

/** 获取应用配置列表 */
export async function getAppConfigListApi(params: AppConfigApi.ListParams) {
  return requestClient.get<{ items: AppConfigApi.Item[]; total: number }>(
    '/admin/app-config/list',
    { params },
  );
}

/** 编辑应用配置项 */
export async function editAppConfigApi(data: AppConfigApi.EditParams) {
  return requestClient.post('/admin/app-config/edit', data);
}

/** 删除应用配置项 */
export async function deleteAppConfigApi(ids: string[]) {
  return requestClient.post('/admin/app-config/delete', { ids });
}

/** 设置应用配置状态 */
export async function setAppConfigStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/app-config/status', { ids, status });
}

/** 根据 key 获取应用配置值 */
export async function getAppConfigByKeyApi(params: { configKey: string }) {
  return requestClient.get<string>('/admin/app-config/key', { params });
}
