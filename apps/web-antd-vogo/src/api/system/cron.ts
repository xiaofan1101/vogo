import { requestClient } from '#/api/request';

export namespace CronApi {
  export interface Item {
    id: string;
    name: string;
    groupName: string;
    invokeTarget: string;
    cronExpression: string;
    misfirePolicy: number;
    concurrent: number;
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    name?: string;
    groupName?: string;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    name: string;
    groupName: string;
    invokeTarget: string;
    cronExpression: string;
    misfirePolicy?: number;
    concurrent?: number;
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取定时任务列表 */
export async function getCronListApi(params: CronApi.ListParams) {
  return requestClient.get<{ items: CronApi.Item[]; total: number }>('/admin/cron/list', {
    params,
  });
}

/** 编辑定时任务 */
export async function editCronApi(data: CronApi.EditParams) {
  return requestClient.post('/admin/cron/edit', data);
}

/** 删除定时任务 */
export async function deleteCronApi(ids: string[]) {
  return requestClient.post('/admin/cron/delete', { ids });
}

/** 设置定时任务状态 */
export async function setCronStatusApi(id: string, status: number) {
  return requestClient.post('/admin/cron/status', { id, status });
}

export async function runCronApi(id: string) {
  return requestClient.post('/admin/cron/run', { id });
}
