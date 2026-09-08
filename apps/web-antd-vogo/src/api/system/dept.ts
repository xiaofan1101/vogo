import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace DeptApi {
  export interface Item extends AuditInfo {
    identitySourceId?: string;
    id: string;
    pid: string;
    name: string;
    leader: string;
    phone: string;
    email: string;
    status: number;
    sort: number;
    remark: string;
    children?: Item[];
  }
  export interface EditParams {
    id?: string;
    pid?: string;
    name: string;
    leader?: string;
    phone?: string;
    email?: string;
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取部门列表 */
export async function getDeptListApi() {
  return requestClient.get<DeptApi.Item[]>('/admin/dept/list');
}

/** 编辑部门 */
export async function editDeptApi(data: DeptApi.EditParams) {
  return requestClient.post('/admin/dept/edit', data);
}

/** 删除部门 */
export async function deleteDeptApi(ids: string[]) {
  return requestClient.post('/admin/dept/delete', { ids });
}

/** 设置部门状态 */
export async function setDeptStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/dept/status', { ids, status });
}
