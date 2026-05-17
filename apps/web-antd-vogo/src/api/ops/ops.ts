import { requestClient } from "#/api/request";

export namespace OpsApi {
  export interface StatusItem {
    name: string;
    status: string;
    message: string;
  }

  export interface CronLogItem {
    id: number;
    tenantId: string;
    taskName: string;
    invokeTarget: string;
    status: number;
    error: string;
    duration: number;
    startedAt: string;
    finishedAt: string;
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

  export interface Overview {
    statuses: StatusItem[];
    recentCronLog: CronLogItem[];
  }
}

export async function getOpsOverviewApi() {
  return requestClient.get<OpsApi.Overview>("/admin/ops/overview");
}

export async function getOpsHealthApi() {
  return requestClient.get<{ statuses: OpsApi.StatusItem[] }>("/admin/ops/health");
}

export async function getOpsCronLogApi(params: Record<string, any>) {
  return requestClient.get<{ items: OpsApi.CronLogItem[]; total: number }>(
    "/admin/ops/cron-log/list",
    { params },
  );
}

export async function getOpsMigrationApi(params: Record<string, any>) {
  return requestClient.get<{ items: OpsApi.MigrationItem[]; total: number }>(
    "/admin/ops/migration/list",
    { params },
  );
}

export async function getOpsStorageApi() {
  return requestClient.get<OpsApi.StorageInfo>("/admin/ops/storage");
}
