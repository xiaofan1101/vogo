import type { ListOrder } from '#/api/core/list';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';

export namespace SystemOperationsApi {
  export interface ExportTaskItem {
    id: string;
    exportType: string;
    query: Record<string, any>;
    status: string;
    progress: number;
    rowCount: number;
    fileName: string;
    fileSize: number;
    error: string;
    expiresAt: string;
    startedAt: string;
    finishedAt: string;
    createdBy: string;
    /** 提交人，审计视图下区分不同用户的任务 */
    createdByName: string;
    createdAt: string;
    updatedAt: string;
  }

  export interface QueueOverviewItem {
    queue: string;
    total: number;
    pending: number;
    processing: number;
    failed: number;
    oldestPendingSeconds: number;
    latestError: string;
  }

  export interface QueueItem {
    queue: string;
    id: string;
    subject: string;
    status: string;
    retryCount: number;
    error: string;
    createdAt: string;
    updatedAt: string;
    canRetry: boolean;
    canCancel: boolean;
  }
}

export function previewExportTaskApi(exportType: string, query: Record<string, unknown>) {
  return requestClient.post<{ total: number; confirmRequired: boolean }>(
    '/admin/export-task/preview',
    { exportType, query },
  );
}

export function createExportTaskApi(
  exportType: string,
  query: Record<string, unknown>,
  confirmed: boolean,
) {
  return requestClient.post<{ id: string }>('/admin/export-task/create', {
    exportType,
    query,
    confirmed,
  });
}

export function getExportTaskListApi(
  params: ListOrder & Record<string, any>,
  options?: ListRequestOptions,
) {
  return requestClient.get<{
    items: SystemOperationsApi.ExportTaskItem[];
    total: number;
    totalCapped?: boolean;
  }>('/admin/export-task/list', { params, ...options });
}

export function getExportTaskDetailApi(id: string) {
  return requestClient.get<{ item: SystemOperationsApi.ExportTaskItem }>(
    '/admin/export-task/detail',
    { params: { id } },
  );
}

export function cancelExportTaskApi(ids: string[], pendingOnly = false) {
  return requestClient.post('/admin/export-task/cancel', { ids, pendingOnly });
}

export function retryExportTaskApi(ids: string[]) {
  return requestClient.post('/admin/export-task/retry', { ids });
}

export function downloadExportTaskApi(id: string) {
  return requestClient.download('/admin/export-task/download', { params: { id } });
}

export function getQueueOverviewApi() {
  return requestClient.get<{ items: SystemOperationsApi.QueueOverviewItem[] }>(
    '/admin/queue/overview',
  );
}

export function getQueueListApi(params: Record<string, any>) {
  return requestClient.get<{ items: SystemOperationsApi.QueueItem[]; total: number }>(
    '/admin/queue/list',
    { params },
  );
}

/** 把选中的失败项重新排队；任一项状态已变化时整批不生效 */
export function retryQueueItemsApi(queue: string, ids: string[]) {
  return requestClient.post('/admin/queue/retry', { ids, queue });
}

export function cancelQueueItemApi(queue: string, ids: string[], pendingOnly = false) {
  return requestClient.post('/admin/queue/cancel', { ids, pendingOnly, queue });
}
