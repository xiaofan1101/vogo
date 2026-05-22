import { requestClient } from "#/api/request";

export namespace DataIntegrationApi {
  export interface DataSourceItem {
    code: string;
    config?: Record<string, any>;
    createdAt: string;
    id: string;
    name: string;
    remark: string;
    sourceType: string;
    status: number;
    tenantId: string;
  }

  export interface DataSourceEditParams {
    code: string;
    config?: Record<string, any>;
    id?: string;
    name: string;
    remark?: string;
    sourceType: string;
    status?: number;
  }

  export interface CleanTaskItem {
    cleanConfig?: Record<string, any>;
    cleanEnabled: boolean;
    cleanErrorPolicy: string;
    code: string;
    config?: Record<string, any>;
    createdAt: string;
    dispatchConfig?: Record<string, any>;
    eventType: string;
    id: string;
    name: string;
    remark: string;
    sourceCode: string;
    sourceId: string;
    sourceType: string;
    status: number;
    tenantId: string;
  }

  export interface CleanTaskEditParams {
    cleanConfig?: Record<string, any>;
    cleanEnabled?: boolean;
    cleanErrorPolicy?: string;
    code: string;
    config?: Record<string, any>;
    dispatchConfig?: Record<string, any>;
    eventType?: string;
    id?: string;
    name: string;
    remark?: string;
    sourceId: string;
    status?: number;
  }

  export interface CleanTaskDeleteParams {
    all?: boolean;
    broker?: string;
    bucket?: string;
    filterStatus?: number;
    groupId?: string;
    ids?: string[];
    keyword?: string;
    path?: string;
    prefix?: string;
    sourceId?: string;
    sourceType?: string;
    topic?: string;
    username?: string;
  }

  export interface CleanTaskStatusParams extends CleanTaskDeleteParams {
    id?: string;
    status: number;
  }

  export interface CleanTaskSampleParams {
    cleanConfig?: Record<string, any>;
    config?: Record<string, any>;
    id?: string;
    limit?: number;
    sourceId: string;
    timeoutSeconds?: number;
  }

  export interface OutputSourceItem {
    code: string;
    config?: Record<string, any>;
    createdAt: string;
    id: string;
    name: string;
    remark: string;
    outputType: string;
    status: number;
    tenantId: string;
  }

  export interface OutputSourceEditParams {
    code: string;
    config?: Record<string, any>;
    id?: string;
    name: string;
    remark?: string;
    outputType: string;
    status?: number;
  }

  export interface FieldItem {
    default?: any;
    description?: string;
    enums?: string[];
    jsonPath?: string;
    name: string;
    required?: boolean;
    title: string;
    type: string;
  }

  export interface FieldTemplateItem {
    createdAt?: string;
    eventType: string;
    examples?: Record<string, any>[];
    fields: FieldItem[];
    id: string;
    remark?: string;
    scope: string;
    status: number;
    tenantId?: string;
    title: string;
  }

  export interface FieldTemplateEditParams {
    eventType: string;
    examples?: Record<string, any>[];
    fields: FieldItem[];
    id?: string;
    remark?: string;
    scope?: string;
    status?: number;
    title: string;
  }

  export interface AgentItem {
    agentId: string;
    availableSlots: number;
    capabilities: string[];
    hostname: string;
    lastSeenAt: string;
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

export async function getDataIntegrationSourceListApi(params: {
  keyword?: string;
  page?: number;
  pageSize?: number;
  sourceType?: string;
  status?: number;
}) {
  return requestClient.get<{ items: DataIntegrationApi.DataSourceItem[]; total: number }>(
    "/admin/data-integration/source/list",
    { params },
  );
}

export async function editDataIntegrationSourceApi(data: DataIntegrationApi.DataSourceEditParams) {
  return requestClient.post<{ id: string }>("/admin/data-integration/source/edit", data);
}

export async function deleteDataIntegrationSourceApi(ids: string[]) {
  return requestClient.post("/admin/data-integration/source/delete", { ids });
}

export async function setDataIntegrationSourceStatusApi(id: string, status: number) {
  return requestClient.post("/admin/data-integration/source/status", { id, status });
}

export async function testDataIntegrationSourceApi(data: {
  config?: Record<string, any>;
  sourceType: string;
}) {
  return requestClient.post<{ message: string; success: boolean }>(
    "/admin/data-integration/source/test",
    data,
  );
}

export async function getDataIntegrationCleanTaskListApi(params: {
  broker?: string;
  bucket?: string;
  groupId?: string;
  keyword?: string;
  page?: number;
  pageSize?: number;
  path?: string;
  prefix?: string;
  sourceId?: string;
  sourceType?: string;
  status?: number;
  topic?: string;
  username?: string;
}) {
  return requestClient.get<{ items: DataIntegrationApi.CleanTaskItem[]; total: number }>(
    "/admin/data-integration/clean/list",
    { params },
  );
}

export async function editDataIntegrationCleanTaskApi(
  data: DataIntegrationApi.CleanTaskEditParams,
) {
  return requestClient.post<{ id: string }>("/admin/data-integration/clean/edit", data);
}

export async function deleteDataIntegrationCleanTaskApi(
  data: DataIntegrationApi.CleanTaskDeleteParams | string[],
) {
  return requestClient.post(
    "/admin/data-integration/clean/delete",
    Array.isArray(data) ? { ids: data } : data,
  );
}

export async function setDataIntegrationCleanTaskStatusApi(
  data: DataIntegrationApi.CleanTaskStatusParams,
): Promise<void>;
export async function setDataIntegrationCleanTaskStatusApi(
  id: string,
  status: number,
): Promise<void>;
export async function setDataIntegrationCleanTaskStatusApi(
  dataOrId: DataIntegrationApi.CleanTaskStatusParams | string,
  status?: number,
) {
  return requestClient.post(
    "/admin/data-integration/clean/status",
    typeof dataOrId === "string" ? { id: dataOrId, status } : dataOrId,
  );
}

export async function testDataIntegrationCleanTaskApi(data: {
  config?: Record<string, any>;
  sourceId: string;
}) {
  return requestClient.post<{ message: string; success: boolean }>(
    "/admin/data-integration/clean/test",
    data,
  );
}

export async function sampleDataIntegrationCleanTaskApi(
  data: DataIntegrationApi.CleanTaskSampleParams,
) {
  return requestClient.post<{ items: DataIntegrationApi.AgentFieldItem[]; total: number }>(
    "/admin/data-integration/clean/sample",
    data,
  );
}

export async function getDataIntegrationOutputSourceListApi(params: {
  keyword?: string;
  outputType?: string;
  page?: number;
  pageSize?: number;
  status?: number;
}) {
  return requestClient.get<{ items: DataIntegrationApi.OutputSourceItem[]; total: number }>(
    "/admin/data-integration/output-source/list",
    { params },
  );
}

export async function editDataIntegrationOutputSourceApi(
  data: DataIntegrationApi.OutputSourceEditParams,
) {
  return requestClient.post<{ id: string }>("/admin/data-integration/output-source/edit", data);
}

export async function deleteDataIntegrationOutputSourceApi(ids: string[]) {
  return requestClient.post("/admin/data-integration/output-source/delete", { ids });
}

export async function setDataIntegrationOutputSourceStatusApi(id: string, status: number) {
  return requestClient.post("/admin/data-integration/output-source/status", { id, status });
}

export async function testDataIntegrationOutputSourceApi(data: {
  config?: Record<string, any>;
  message?: string;
  outputType: string;
}) {
  return requestClient.post<{ message: string; success: boolean }>(
    "/admin/data-integration/output-source/test",
    data,
  );
}

export async function getDataIntegrationFieldTemplateListApi(params?: {
  eventType?: string;
  keyword?: string;
  status?: number;
}) {
  return requestClient.get<DataIntegrationApi.FieldTemplateItem[]>(
    "/admin/data-integration/field-template/list",
    {
      params,
    },
  );
}

export async function editDataIntegrationFieldTemplateApi(
  data: DataIntegrationApi.FieldTemplateEditParams,
) {
  return requestClient.post<{ id: string }>("/admin/data-integration/field-template/edit", data);
}

export async function deleteDataIntegrationFieldTemplateApi(ids: string[]) {
  return requestClient.post("/admin/data-integration/field-template/delete", { ids });
}

export async function setDataIntegrationFieldTemplateStatusApi(id: string, status: number) {
  return requestClient.post("/admin/data-integration/field-template/status", { id, status });
}

export async function getDataIntegrationAgentListApi() {
  return requestClient.get<{ items: DataIntegrationApi.AgentItem[]; total: number }>(
    "/admin/data-integration/agent/list",
  );
}

export async function getDataIntegrationAgentTaskListApi(params?: {
  agentId?: string;
  taskId?: string;
}) {
  return requestClient.get<{ items: DataIntegrationApi.AgentTaskItem[]; total: number }>(
    "/admin/data-integration/agent-task/list",
    { params },
  );
}

export async function getDataIntegrationAgentShardListApi(params?: {
  agentId?: string;
  taskId?: string;
}) {
  return requestClient.get<{ items: DataIntegrationApi.AgentShardItem[]; total: number }>(
    "/admin/data-integration/agent-shard/list",
    { params },
  );
}

export async function getDataIntegrationAgentFieldListApi(params: { taskId: string }) {
  return requestClient.get<{ items: DataIntegrationApi.AgentFieldItem[]; total: number }>(
    "/admin/data-integration/agent-field/list",
    { params },
  );
}
