import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';
import { randomUUID } from '#/utils/random-uuid';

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
    remark: string;
    /** 下一次计划执行时间，停用或没有计划时为空 */
    nextTriggerAt: string;
    /** 最近一次执行的状态，从未执行时为 null；取值与执行日志一致 */
    lastRunStatus: null | number;
    lastRunAt: string;
    lastRunError: string;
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
    /** 为 '0' 表示未人工确认 */
    confirmedBy: string;
    confirmedAt: string;
    confirmRemark: string;
  }
  /** 人工确认结果未知的执行 */
  export interface ConfirmParams {
    ids: string[];
    result: 'failed' | 'succeeded';
    remark: string;
  }
  export interface LogListParams extends ListOrder {
    taskId?: string;
    page?: number;
    pageSize?: number;
    status?: number;
    taskName?: string;
    invokeTarget?: string;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
  }
}

/** 获取定时任务列表 */
export async function getCronListApi(params: CronApi.ListParams) {
  return requestClient.get<{ items: CronApi.Item[]; total: number }>('/admin/cron/list', {
    params,
  });
}

/** 新增定时任务 */
export async function createCronApi(data: CreatePayload<CronApi.EditParams>) {
  return requestClient.post('/admin/cron/create', data);
}

/** 修改定时任务 */
export async function updateCronApi(data: UpdatePayload<CronApi.EditParams>) {
  return requestClient.post('/admin/cron/update', data);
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
  return requestClient.post('/admin/cron/run', { id, requestId: randomUUID() });
}

/** 获取指定定时任务的执行日志 */
export async function getCronLogApi(params: CronApi.LogListParams, options?: ListRequestOptions) {
  return requestClient.get<{ items: CronApi.LogItem[]; total: number; totalCapped?: boolean }>(
    '/admin/cron/log/list',
    { params, ...options },
  );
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

/** 人工确认结果未知的执行；确认失败后可以重试 */
export async function confirmCronLogApi(data: CronApi.ConfirmParams) {
  return requestClient.post('/admin/cron/log/confirm', data);
}

/** 获取可以作为调用目标的已注册处理器 */
export async function getCronHandlersApi() {
  return requestClient.get<{ items: string[] }>('/admin/cron/handlers');
}

/** 预览 Cron 表达式接下来的触发时间 */
export async function previewCronApi(expression: string) {
  return requestClient.get<{ times: string[]; valid: boolean }>('/admin/cron/preview', {
    params: { expression },
  });
}
