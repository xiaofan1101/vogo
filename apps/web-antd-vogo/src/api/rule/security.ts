import { requestClient } from "#/api/request";

export namespace SecurityApi {
  export interface EventItem {
    id: number;
    eventType: string;
    attackType: string;
    riskLevel: string;
    riskScore: number;
    sourceIp: string;
    username: string;
    userId: number;
    path: string;
    method: string;
    userAgent: string;
    evidence: string;
    status: string;
    matchedRuleId: number;
    handledBy: number;
    handledRemark: string;
    createdAt: string;
    handledAt: string;
  }

  export interface BlockIpItem {
    id: number;
    ip: string;
    reason: string;
    source: string;
    expiresAt: string;
    status: number;
    createdAt: string;
  }

  export interface Stats {
    attackTrend: { attackType: string; count: number; date: string }[];
    blockedIps: number;
    highRiskEvents: number;
    lockedAccounts: number;
    openEvents: number;
  }
}

export async function getSecurityEventListApi(params: Record<string, any>) {
  return requestClient.get<{ items: SecurityApi.EventItem[]; total: number }>(
    "/admin/security/event/list",
    { params },
  );
}

export async function setSecurityEventStatusApi(id: number, status: string, remark?: string) {
  return requestClient.post("/admin/security/event/status", { id, remark, status });
}

export async function getSecurityBlockIpListApi(params: Record<string, any>) {
  return requestClient.get<{ items: SecurityApi.BlockIpItem[]; total: number }>(
    "/admin/security/block-ip/list",
    { params },
  );
}

export async function editSecurityBlockIpApi(data: Partial<SecurityApi.BlockIpItem>) {
  return requestClient.post<{ id: number }>("/admin/security/block-ip/edit", data);
}

export async function deleteSecurityBlockIpApi(ids: number[]) {
  return requestClient.post("/admin/security/block-ip/delete", { ids });
}

export async function unlockSecurityAccountApi(data: { userId?: number; username: string }) {
  return requestClient.post("/admin/security/account/unlock", data);
}

export async function getSecurityStatsApi(days = 7) {
  return requestClient.get<SecurityApi.Stats>("/admin/security/stats", { params: { days } });
}
