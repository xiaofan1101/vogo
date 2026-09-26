import { requestClient } from '#/api/request';

export namespace OperLogApi {
  export interface Item {
    id: string;
    title: string;
    method: string;
    url: string;
    ip: string;
    userAgent: string;
    requestBody: string;
    responseBody: string;
    status: 1 | 2 | 3;
    duration: number;
    userId: string;
    username: string;
    createdAt: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    title?: string;
    username?: string;
    status?: number;
    beginTime?: string;
    endTime?: string;
  }
}

/** 获取操作日志列表 */
export async function getOperLogListApi(params: OperLogApi.ListParams) {
  return requestClient.get<{ items: OperLogApi.Item[]; total: number }>('/admin/oper-log/list', {
    params,
  });
}

/** 删除操作日志 */
export async function deleteOperLogApi(ids: string[]) {
  return requestClient.post('/admin/oper-log/delete', { ids });
}

/** 清空操作日志 */
export async function cleanOperLogApi() {
  return requestClient.post('/admin/oper-log/clean', {});
}
