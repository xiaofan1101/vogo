import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace CronApi {
  export interface Item extends AuditInfo {
    id: string;
    name: string;
    groupName: string;
    invokeTarget: string;
    cronExpression: string;
    misfirePolicy: number;
    concurrent: boolean;
    status: number;
    sort: number;
    remark: string;
  }
  export interface ListParams {
    invokeTarget?: string;
    createdFrom?: string;
    createdTo?: string;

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
    concurrent?: boolean;
    status?: number;
    sort?: number;
    remark?: string;
  }
  export interface LogItem {
    taskId: string;
    triggerKind: 'manual' | 'retry' | 'scheduled';
    createdAt: string;
    id: string;
    tenantId: string;
    taskName: string;
    invokeTarget: string;
    status: number;
    error: string;
    duration: number;
    startedAt: string;
    finishedAt: string;
    retryOf: string;
  }
  export interface LogListParams {
    taskId?: string;
    page?: number;
    pageSize?: number;
    status?: number;
    taskName?: string;
    invokeTarget?: string;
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
export async function setCronStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/cron/status', { ids, status });
}

export async function runCronApi(id: string) {
  return requestClient.post('/admin/cron/run', { id, requestId: crypto.randomUUID() });
}

/** 获取指定定时任务的执行日志 */
export async function getCronLogApi(params: CronApi.LogListParams) {
  return requestClient.get<{ items: CronApi.LogItem[]; total: number }>('/admin/cron/log/list', {
    params,
  });
}

/** 获取定时任务日志详情 */
export async function getCronLogDetailApi(id: string) {
  return requestClient.get<{ item: CronApi.LogItem }>('/admin/cron/log/detail', {
    params: { id },
  });
}

/** 重试失败的定时任务 */
export async function retryCronLogApi(id: string) {
  return requestClient.post('/admin/cron/log/retry', { id });
}

/** 删除选中的定时任务日志 */
export async function clearCronLogApi(ids: string[]) {
  return requestClient.post('/admin/cron/log/clear', { ids });
}
