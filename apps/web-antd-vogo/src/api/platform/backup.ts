import { requestClient } from '#/api/request';

export namespace TenantBackupApi {
  export interface Item {
    id: string;
    tenantId: string;
    type: string;
    status: string;
    driver: string;
    path: string;
    url: string;
    size: number;
    error: string;
    remark: string;
    createdBy: number;
    createdAt: string;
    attempts: number;
    startedAt: string;
    finishedAt: string;
    nextAttemptAt: string;
  }
}

export async function getTenantBackupListApi(params: Record<string, any>) {
  return requestClient.get<{ items: TenantBackupApi.Item[]; total: number }>(
    '/admin/platform/backup/list',
    { params },
  );
}

export async function exportTenantBackupApi(tenantId: string, remark?: string) {
  return requestClient.post<{ id: string; path: string; size: number; status: string }>(
    '/admin/platform/backup/export',
    { remark, tenantId },
  );
}

export async function restoreTenantBackupApi(
  id: string,
  params?: { name?: string; tenantId?: string },
) {
  return requestClient.post<{ tenantId: string }>('/admin/platform/backup/restore', {
    id,
    name: params?.name,
    tenantId: params?.tenantId,
  });
}

export async function downloadTenantBackupApi(id: string) {
  return requestClient.download<Blob>('/admin/platform/backup/download', {
    params: { id },
  });
}
