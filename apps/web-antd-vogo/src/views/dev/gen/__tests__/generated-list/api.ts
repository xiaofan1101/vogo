// vogo:generated
import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace AdminRoleApi {
  export interface ListParams {
    sortBy?: string;
    sortDirection?: 'asc' | 'desc';
    createdFrom?: string;
    createdTo?: string;
    filters?: string;
    page?: number;
    pageSize?: number;
    id?: string[];
    name?: string;
    code?: string[];
    dataScope?: number;
    validFromFrom?: string;
    validFromTo?: string;
    status?: number;
    sortFrom?: number;
    sortTo?: number;
    remark?: string;
    isBuiltin?: boolean;
    birthdayFrom?: string;
    birthdayTo?: string;
    level?: (number | string)[];
  }

  export interface Item extends AuditInfo {
    id: string;
    name?: string;
    code?: string;
    status?: number;
    sort?: number;
  }

  export interface EditParams {
    id?: string;
    name?: string;
    code?: string;
    sort?: number;
    remark?: string;
  }

  export interface ListResult {
    items: Item[];
    total: number;
  }
}

export async function getAdminRoleListApi(params: AdminRoleApi.ListParams) {
  return requestClient.get<AdminRoleApi.ListResult>('/admin/gencheck/admin_role/list', { params });
}

/** 按 id 取编辑表单的完整数据（全部可编辑字段），列表行只有进列表的字段。 */
export async function getAdminRoleDetailApi(id: string) {
  return requestClient.get<AdminRoleApi.EditParams>('/admin/gencheck/admin_role/detail', {
    params: { id },
  });
}

export async function createAdminRoleApi(
  data: Omit<AdminRoleApi.EditParams, 'id'> & { id?: never },
) {
  return requestClient.post('/admin/gencheck/admin_role/create', data);
}

export async function updateAdminRoleApi(
  data: Omit<AdminRoleApi.EditParams, 'id'> & { id: string },
) {
  return requestClient.post('/admin/gencheck/admin_role/update', data);
}

export async function deleteAdminRoleApi(ids: string[]) {
  return requestClient.post('/admin/gencheck/admin_role/delete', { ids });
}

export async function setAdminRoleStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/gencheck/admin_role/status', { ids, status });
}
