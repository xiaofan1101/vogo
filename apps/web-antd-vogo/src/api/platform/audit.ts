import { requestClient } from '#/api/request';

export namespace PlatformAuditApi {
  export interface Item {
    id: string;
    module: string;
    action: string;
    targetId: string;
    actorId: string;
    actorName: string;
    traceId: string;
    beforeData: string;
    afterData: string;
    createdAt: string;
  }

  /** 租户详情「最近操作」里的一条：做了什么、谁做的、什么时候。 */
  export interface Activity {
    id: string;
    module: string;
    action: string;
    actorName: string;
    createdAt: string;
  }

  export interface ListParams {
    page?: number;
    pageSize?: number;
    module?: string;
    action?: string;
    targetId?: string;
    traceId?: string;
    beginTime?: string;
    endTime?: string;
  }
}

export async function getPlatformAuditListApi(params: PlatformAuditApi.ListParams) {
  return requestClient.get<{ items: PlatformAuditApi.Item[]; total: number }>(
    '/admin/platform/audit/list',
    { params },
  );
}

/** 平台对这个租户最近做过的操作（租户维护和租户备份），最新的在前，最多 10 条。 */
export async function getTenantActivitiesApi(tenantId: string) {
  return requestClient.get<{ items: PlatformAuditApi.Activity[] }>(
    '/admin/platform/audit/tenant-activities',
    { params: { tenantId } },
  );
}
