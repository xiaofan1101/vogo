// vogo:generated
import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace AdminDeptApi {
  export interface ListParams {
    sortBy?: string;
    sortDirection?: 'asc' | 'desc';
    createdFrom?: string;
    createdTo?: string;
    filters?: string;
    page?: number;
    pageSize?: number;
    pid?: string;
    nodeId?: string;
    excludeId?: string;
    treeParentId?: string;
    name?: string;
  }

  export interface Item extends AuditInfo {
    id: string;
    hasChildren: boolean;
    treePath?: string;
    treeParentName?: string;
    pid?: string;
    name?: string;
  }

  export interface EditParams {
    id?: string;
    pid?: string;
    name?: string;
    remark?: string;
  }

  export interface ListResult {
    items: Item[];
    total: number;
  }
}

export async function getAdminDeptListApi(params: AdminDeptApi.ListParams) {
  return requestClient.get<AdminDeptApi.ListResult>('/admin/gencheck/admin_dept/list', { params });
}

/** 按 id 取编辑表单的完整数据（全部可编辑字段），列表行只有进列表的字段。 */
export async function getAdminDeptDetailApi(id: string) {
  return requestClient.get<AdminDeptApi.EditParams>('/admin/gencheck/admin_dept/detail', {
    params: { id },
  });
}

export async function createAdminDeptApi(
  data: Omit<AdminDeptApi.EditParams, 'id'> & { id?: never },
) {
  return requestClient.post('/admin/gencheck/admin_dept/create', data);
}

export async function updateAdminDeptApi(
  data: Omit<AdminDeptApi.EditParams, 'id'> & { id: string },
) {
  return requestClient.post('/admin/gencheck/admin_dept/update', data);
}

export async function deleteAdminDeptApi(ids: string[]) {
  return requestClient.post('/admin/gencheck/admin_dept/delete', { ids });
}
