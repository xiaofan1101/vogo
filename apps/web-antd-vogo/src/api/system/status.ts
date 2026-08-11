import { requestClient } from '#/api/request';

export namespace SystemStatusApi {
  export interface CronLogItem {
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

  export interface MigrationItem {
    tenantId: string;
    schemaName: string;
    version: string;
    status: string;
    error: string;
    appliedAt: string;
    updatedAt: string;
  }

  export interface StorageInfo {
    driver: string;
    fileCount: number;
    totalSize: number;
    publicPrefix: string;
  }
}

export async function getSystemCronLogApi(params: Record<string, any>) {
  return requestClient.get<{ items: SystemStatusApi.CronLogItem[]; total: number }>(
    '/admin/system/cron-log/list',
    { params },
  );
}

export async function getSystemCronLogDetailApi(id: string) {
  return requestClient.get<{ item: SystemStatusApi.CronLogItem }>('/admin/system/cron-log/detail', {
    params: { id },
  });
}

export async function retrySystemCronLogApi(id: string) {
  return requestClient.post('/admin/system/cron-log/retry', { id });
}

export async function clearSystemCronLogApi(ids: string[] = []) {
  return requestClient.post('/admin/system/cron-log/clear', { ids });
}

export async function getSystemMigrationApi(params: Record<string, any>) {
  return requestClient.get<{ items: SystemStatusApi.MigrationItem[]; total: number }>(
    '/admin/system/migration/list',
    { params },
  );
}

export async function getSystemStorageApi() {
  return requestClient.get<SystemStatusApi.StorageInfo>('/admin/system/storage');
}
