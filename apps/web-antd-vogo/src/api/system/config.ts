import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace ConfigApi {
  export interface Item extends AuditInfo {
    id: string;
    groupName: string;
    name: string;
    key: string;
    value: string;
    type: string;
    status: number;
    sort: number;
    remark: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    name?: string;
    key?: string;
    groupName?: string;
  }
  export interface EditParams {
    id?: string;
    groupName: string;
    name: string;
    key: string;
    value: string;
    type?: string;
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取配置列表 */
export async function getConfigListApi(params: ConfigApi.ListParams) {
  return requestClient.get<{ items: ConfigApi.Item[]; total: number }>('/admin/config/list', {
    params,
  });
}

/** 编辑配置 */
export async function editConfigApi(data: ConfigApi.EditParams) {
  return requestClient.post('/admin/config/edit', data);
}

/** 删除配置 */
export async function deleteConfigApi(ids: string[]) {
  return requestClient.post('/admin/config/delete', { ids });
}

/** 根据 key 获取配置值 */
export async function getConfigByKeyApi(key: string) {
  return requestClient.get<string>('/admin/config/key', {
    params: { key },
  });
}
