import type { AuditInfo } from '#/api/core/audit';
import type { SiblingOrder } from '#/api/core/sibling-order';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';

export namespace DeptApi {
  export interface Item extends AuditInfo {
    identitySourceId?: string;
    id: string;
    pid: string;
    name: string;
    /** 负责人用户 ID，'0' 表示未指定。 */
    leaderUserId: string;
    leaderUserName: string;
    status: number;
    canReorder?: boolean;
    sort: number;
    remark: string;
    children?: Item[];
  }
  export interface EditParams {
    id?: string;
    pid?: string;
    name: string;
    leaderUserId?: string;
    status?: number;
    remark?: string;
  }
}

/** 获取部门列表 */
export async function getDeptListApi() {
  return requestClient.get<DeptApi.Item[]>('/admin/dept/list');
}

/** 新增部门 */
export async function createDeptApi(data: CreatePayload<DeptApi.EditParams>) {
  return requestClient.post('/admin/dept/create', data);
}

/** 修改部门 */
export async function updateDeptApi(data: UpdatePayload<DeptApi.EditParams>) {
  return requestClient.post('/admin/dept/update', data);
}

/** 删除部门 */
export async function deleteDeptApi(ids: string[]) {
  return requestClient.post('/admin/dept/delete', { ids });
}

/** 设置部门状态 */
export async function setDeptStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/dept/status', { ids, status });
}

export function sortDeptApi(order: SiblingOrder) {
  return requestClient.post('/admin/dept/sort', order);
}
