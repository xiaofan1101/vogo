import { requestClient } from "#/api/request";

export namespace AgentApi {
  export interface AgentItem {
    agentId: string;
    approvedAt: string;
    availableSlots: number;
    capabilities: string[];
    certificateFingerprint: string;
    dispatchAllowed: boolean;
    dispatchStatus: string;
    hostname: string;
    lastSeenAt: string;
    online: boolean;
    onlineStatus: string;
    registerStatus: string;
    registeredAt: string;
    remark: string;
    totalSlots: number;
    version: string;
  }

  export interface AgentListParams {
    agentId?: string;
    capability?: string;
    dispatchStatus?: string;
    onlineStatus?: string;
    registerStatus?: string;
  }

  export interface AgentFieldItem {
    agentIds: string[];
    count: number;
    fieldPath: string;
    fieldType: string;
    firstSeenAt: string;
    lastSeenAt: string;
    nullCount: number;
    sampleValues: string[];
    taskId: string;
    typeStats: Record<string, number>;
  }

  export interface AgentTaskItem {
    agentId: string;
    cleanTps: number;
    configVersion: number;
    lastSeenAt: string;
    outputTps: number;
    readTps: number;
    shardCount: number;
    sourceType: string;
    status: string;
    taskCode: string;
    taskId: string;
    tenantId: string;
  }

  export interface AgentShardItem {
    agentId: string;
    checkpoint: string;
    configVersion: number;
    lastSeenAt: string;
    shardKey: string;
    status: string;
    taskId: string;
    tenantId: string;
  }
}

export async function getAgentListApi(params?: AgentApi.AgentListParams) {
  return requestClient.get<{ items: AgentApi.AgentItem[]; total: number }>("/admin/agent/list", {
    params,
  });
}

export async function approveAgentApi(agentId: string, remark = "") {
  return requestClient.post("/admin/agent/approve", { agentId, remark });
}

export async function setAgentDispatchApi(agentId: string, dispatchStatus: string, remark = "") {
  return requestClient.post("/admin/agent/dispatch", { agentId, dispatchStatus, remark });
}

export async function rejectAgentApi(
  agentId: string,
  registerStatus: "rejected" | "revoked",
  remark = "",
) {
  return requestClient.post("/admin/agent/reject", { agentId, registerStatus, remark });
}

export async function getAgentTaskListApi(params?: { agentId?: string; taskId?: number | string }) {
  return requestClient.get<{ items: AgentApi.AgentTaskItem[]; total: number }>(
    "/admin/agent/task/list",
    { params },
  );
}

export async function getAgentShardListApi(params?: {
  agentId?: string;
  taskId?: number | string;
}) {
  return requestClient.get<{ items: AgentApi.AgentShardItem[]; total: number }>(
    "/admin/agent/shard/list",
    { params },
  );
}

export async function getAgentFieldListApi(params: { taskId: number | string }) {
  return requestClient.get<{ items: AgentApi.AgentFieldItem[]; total: number }>(
    "/admin/agent/field/list",
    { params },
  );
}
