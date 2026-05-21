import { requestClient } from "#/api/request";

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
    "/admin/platform/audit/list",
    { params },
  );
}
