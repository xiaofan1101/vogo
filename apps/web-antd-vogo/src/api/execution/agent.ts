import { requestClient } from "#/api/request";

export namespace ExecutionApi {
  export interface AgentItem {
    agentId: string;
    availableSlots: number;
    capabilities: string[];
    dispatchAllowed: boolean;
    hostname: string;
    lastSeenAt: string;
    online: boolean;
    totalSlots: number;
    version: string;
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

export async function getExecutionAgentListApi() {
  return requestClient.get<{ items: ExecutionApi.AgentItem[]; total: number }>(
    "/admin/execution/agent/list",
  );
}

export async function getExecutionAgentTaskListApi(params?: { agentId?: string; taskId?: string }) {
  return requestClient.get<{ items: ExecutionApi.AgentTaskItem[]; total: number }>(
    "/admin/execution/agent-task/list",
    { params },
  );
}

export async function getExecutionAgentShardListApi(params?: {
  agentId?: string;
  taskId?: string;
}) {
  return requestClient.get<{ items: ExecutionApi.AgentShardItem[]; total: number }>(
    "/admin/execution/agent-shard/list",
    { params },
  );
}

export async function getExecutionAgentFieldListApi(params: { taskId: string }) {
  return requestClient.get<{ items: ExecutionApi.AgentFieldItem[]; total: number }>(
    "/admin/execution/agent-field/list",
    { params },
  );
}
