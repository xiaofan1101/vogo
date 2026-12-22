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
    /** 操作人能看到它的下级。 */
    hasChildren: boolean;
    /** 搜索和按编号查询时返回：操作人能看到的各级上级，从顶层到直接上级。 */
    treePath?: PathNode[];
  }
  export interface PathNode {
    id: string;
    name: string;
  }
  /**
   * 默认取 pid 的直接下级（不传或 '0' 为顶层）；带 keyword、status 或 filters 时在可见部门里平铺搜索；
   * 带 ids 时按编号回显（最多 100 个）。within 限定只查这个部门和它的下级。
   */
  export interface ListParams {
    pid?: string;
    ids?: string[];
    keyword?: string;
    status?: number;
    filters?: string;
    within?: string;
    page?: number;
    pageSize?: number;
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

/** 部门每批最多返回的条数，与后端 org.DeptPageSize 一致。 */
export const DEPT_PAGE_SIZE = 100;

/** 按上级分批查询部门 */
export async function getDeptListApi(params: DeptApi.ListParams = {}) {
  return requestClient.get<{ items: DeptApi.Item[]; total: number }>('/admin/dept/list', {
    params,
    paramsSerializer: 'brackets',
  });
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
