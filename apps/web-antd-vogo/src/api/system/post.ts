import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';

export namespace PostApi {
  export interface Item extends AuditInfo {
    id: string;
    name: string;
    code: string;
    status: number;
    sort: number;
    remark: string;
  }
  export interface ListParams extends ListOrder {
    code?: string;
    createdFrom?: string;
    createdTo?: string;
    page?: number;
    pageSize?: number;
    name?: string;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    name: string;
    code: string;
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取岗位列表 */
export async function getPostListApi(params: PostApi.ListParams) {
  return requestClient.get<{ items: PostApi.Item[]; total: number }>('/admin/post/list', {
    params,
  });
}

/** 新增岗位 */
export async function createPostApi(data: CreatePayload<PostApi.EditParams>) {
  return requestClient.post('/admin/post/create', data);
}

/** 修改岗位 */
export async function updatePostApi(data: UpdatePayload<PostApi.EditParams>) {
  return requestClient.post('/admin/post/update', data);
}

/** 删除岗位 */
export async function deletePostApi(ids: string[]) {
  return requestClient.post('/admin/post/delete', { ids });
}

/** 设置岗位状态 */
export async function setPostStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/post/status', { ids, status });
}
