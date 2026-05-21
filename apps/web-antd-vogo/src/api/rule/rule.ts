import { requestClient } from "#/api/request";

export namespace RuleApi {
  export interface RuleSetItem {
    code: string;
    createdAt: string;
    id: string;
    name: string;
    remark: string;
    scene: string;
    scope: string;
    sort: number;
    status: number;
    tenantId: string;
  }

  export interface RuleSetEditParams {
    code: string;
    id?: string;
    name: string;
    remark?: string;
    scene?: string;
    scope?: string;
    sort?: number;
    status?: number;
  }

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

  export interface IngestTaskItem {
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

  export interface IngestTaskEditParams {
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

  export interface IngestTaskDeleteParams {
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

  export interface IngestTaskStatusParams extends IngestTaskDeleteParams {
    id?: string;
    status: number;
  }

  export interface OutputSourceItem {
    code: string;
    config?: Record<string, any>;
    createdAt: string;
    id: string;
    name: string;
    remark: string;
    sinkType: string;
    status: number;
    tenantId: string;
  }

  export interface OutputSourceEditParams {
    code: string;
    config?: Record<string, any>;
    id?: string;
    name: string;
    remark?: string;
    sinkType: string;
    status?: number;
  }

  export interface ActionInput {
    actionParams?: Record<string, any>;
    actionType: string;
    sort?: number;
    status?: number;
  }

  export interface ActionItem extends ActionInput {
    id: string;
    ruleId: string;
  }

  export interface Item {
    id: string;
    setId: string;
    tenantId: string;
    scope: string;
    name: string;
    code: string;
    eventType: string;
    decisionType: string;
    decision: string;
    conditionExpression: string;
    conditionJson?: Record<string, any>;
    priority: number;
    stopOnMatch: boolean;
    status: number;
    remark: string;
    createdAt: string;
    actions: ActionItem[];
  }

  export interface ListParams {
    eventType?: string;
    keyword?: string;
    page?: number;
    pageSize?: number;
    setId?: string;
    status?: number;
  }

  export interface EditParams {
    actions?: ActionInput[];
    code?: string;
    conditionExpression: string;
    conditionJson?: Record<string, any>;
    decision?: string;
    decisionType?: string;
    eventType: string;
    id?: string;
    name: string;
    priority?: number;
    remark?: string;
    scope?: string;
    setId?: string;
    status?: number;
    stopOnMatch?: boolean;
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

  export interface EventSchemaItem {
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

  export interface EventSchemaEditParams {
    eventType: string;
    examples?: Record<string, any>[];
    fields: FieldItem[];
    id?: string;
    remark?: string;
    scope?: string;
    status?: number;
    title: string;
  }

  export interface ActionDefinition {
    actionType: string;
    asyncOnly: boolean;
    configSchema?: Record<string, any>;
    createdAt?: string;
    description: string;
    executorType: string;
    group: string;
    id: string;
    paramSchema: Record<string, string>;
    remark?: string;
    scope: string;
    status: number;
    tenantId?: string;
    title: string;
  }

  export interface ActionDefinitionEditParams {
    actionType: string;
    asyncOnly?: boolean;
    configSchema?: Record<string, any>;
    description?: string;
    executorType: string;
    group: string;
    id?: string;
    paramSchema?: Record<string, string>;
    remark?: string;
    scope?: string;
    status?: number;
    title: string;
  }

  export interface LogItem {
    id: string;
    ruleId: string;
    eventType: string;
    decision: string;
    matched: boolean;
    input: string;
    output: string;
    actionResult: string;
    error: string;
    duration: number;
    createdAt: string;
  }

  export interface IngestLogItem {
    id: string;
    sourceId: string;
    sourceCode: string;
    eventType: string;
    payload: string;
    decision: string;
    matchedRuleIds: string;
    status: string;
    error: string;
    createdAt: string;
  }

  export interface OutputLogItem {
    id: string;
    sinkId: string;
    sinkCode: string;
    sinkType: string;
    eventType: string;
    payload: string;
    status: string;
    error: string;
    createdAt: string;
  }

  export interface EventQueueItem {
    id: string;
    eventType: string;
    payload: string;
    status: string;
    retryCount: number;
    error: string;
    scheduledAt: string;
    processedAt: string;
    createdAt: string;
  }

  export interface RuntimeStats {
    failedEvents: number;
    failedOutputs: number;
    pendingEvents: number;
    todayIngest: number;
  }
}

export async function getRuleDataSourceListApi(params: {
  keyword?: string;
  page?: number;
  pageSize?: number;
  sourceType?: string;
  status?: number;
}) {
  return requestClient.get<{ items: RuleApi.DataSourceItem[]; total: number }>(
    "/admin/rule/data-source/list",
    { params },
  );
}

export async function editRuleDataSourceApi(data: RuleApi.DataSourceEditParams) {
  return requestClient.post<{ id: string }>("/admin/rule/data-source/edit", data);
}

export async function deleteRuleDataSourceApi(ids: string[]) {
  return requestClient.post("/admin/rule/data-source/delete", { ids });
}

export async function setRuleDataSourceStatusApi(id: string, status: number) {
  return requestClient.post("/admin/rule/data-source/status", { id, status });
}

export async function testRuleDataSourceApi(data: {
  config?: Record<string, any>;
  sourceType: string;
}) {
  return requestClient.post<{ message: string; success: boolean }>(
    "/admin/rule/data-source/test",
    data,
  );
}

export async function getRuleIngestTaskListApi(params: {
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
  return requestClient.get<{ items: RuleApi.IngestTaskItem[]; total: number }>(
    "/admin/rule/data-clean/list",
    { params },
  );
}

export async function editRuleIngestTaskApi(data: RuleApi.IngestTaskEditParams) {
  return requestClient.post<{ id: string }>("/admin/rule/data-clean/edit", data);
}

export async function deleteRuleIngestTaskApi(data: RuleApi.IngestTaskDeleteParams | string[]) {
  return requestClient.post(
    "/admin/rule/data-clean/delete",
    Array.isArray(data) ? { ids: data } : data,
  );
}

export async function setRuleIngestTaskStatusApi(
  data: RuleApi.IngestTaskStatusParams,
): Promise<void>;
export async function setRuleIngestTaskStatusApi(id: string, status: number): Promise<void>;
export async function setRuleIngestTaskStatusApi(
  dataOrId: RuleApi.IngestTaskStatusParams | string,
  status?: number,
) {
  return requestClient.post(
    "/admin/rule/data-clean/status",
    typeof dataOrId === "string" ? { id: dataOrId, status } : dataOrId,
  );
}

export async function testRuleIngestTaskApi(data: {
  config?: Record<string, any>;
  sourceId: string;
}) {
  return requestClient.post<{ message: string; success: boolean }>(
    "/admin/rule/data-clean/test",
    data,
  );
}

export async function getRuleOutputSourceListApi(params: {
  keyword?: string;
  page?: number;
  pageSize?: number;
  sinkType?: string;
  status?: number;
}) {
  return requestClient.get<{ items: RuleApi.OutputSourceItem[]; total: number }>(
    "/admin/rule/output-source/list",
    { params },
  );
}

export async function editRuleOutputSourceApi(data: RuleApi.OutputSourceEditParams) {
  return requestClient.post<{ id: string }>("/admin/rule/output-source/edit", data);
}

export async function deleteRuleOutputSourceApi(ids: string[]) {
  return requestClient.post("/admin/rule/output-source/delete", { ids });
}

export async function setRuleOutputSourceStatusApi(id: string, status: number) {
  return requestClient.post("/admin/rule/output-source/status", { id, status });
}

export async function testRuleOutputSourceApi(data: {
  config?: Record<string, any>;
  message?: string;
  sinkType: string;
}) {
  return requestClient.post<{ message: string; success: boolean }>(
    "/admin/rule/output-source/test",
    data,
  );
}

export async function getRuleSetListApi(params: {
  keyword?: string;
  page?: number;
  pageSize?: number;
  scene?: string;
  status?: number;
}) {
  return requestClient.get<{ items: RuleApi.RuleSetItem[]; total: number }>(
    "/admin/rule/set/list",
    {
      params,
    },
  );
}

export async function editRuleSetApi(data: RuleApi.RuleSetEditParams) {
  return requestClient.post<{ id: string }>("/admin/rule/set/edit", data);
}

export async function deleteRuleSetApi(ids: string[]) {
  return requestClient.post("/admin/rule/set/delete", { ids });
}

export async function setRuleSetStatusApi(id: string, status: number) {
  return requestClient.post("/admin/rule/set/status", { id, status });
}

export async function getRuleListApi(params: RuleApi.ListParams) {
  return requestClient.get<{ items: RuleApi.Item[]; total: number }>("/admin/rule/list", {
    params,
  });
}

export async function editRuleApi(data: RuleApi.EditParams) {
  return requestClient.post<{ id: string }>("/admin/rule/edit", data);
}

export async function deleteRuleApi(ids: string[]) {
  return requestClient.post("/admin/rule/delete", { ids });
}

export async function setRuleStatusApi(id: string, status: number) {
  return requestClient.post("/admin/rule/status", { id, status });
}

export async function testRuleApi(data: {
  actions?: RuleApi.ActionInput[];
  conditionExpression: string;
  context?: Record<string, any>;
  eventType?: string;
}) {
  return requestClient.post<{ error: string; matched: boolean }>("/admin/rule/test", data);
}

export async function getRuleEventSchemaListApi(params?: {
  eventType?: string;
  keyword?: string;
  status?: number;
}) {
  return requestClient.get<RuleApi.EventSchemaItem[]>("/admin/rule/event-schema/list", {
    params,
  });
}

export async function editRuleEventSchemaApi(data: RuleApi.EventSchemaEditParams) {
  return requestClient.post<{ id: string }>("/admin/rule/event-schema/edit", data);
}

export async function deleteRuleEventSchemaApi(ids: string[]) {
  return requestClient.post("/admin/rule/event-schema/delete", { ids });
}

export async function setRuleEventSchemaStatusApi(id: string, status: number) {
  return requestClient.post("/admin/rule/event-schema/status", { id, status });
}

export async function getRuleActionListApi(params?: {
  group?: string;
  keyword?: string;
  status?: number;
}) {
  return requestClient.get<RuleApi.ActionDefinition[]>("/admin/rule/action/list", { params });
}

export async function editRuleActionApi(data: RuleApi.ActionDefinitionEditParams) {
  return requestClient.post<{ id: string }>("/admin/rule/action/edit", data);
}

export async function deleteRuleActionApi(ids: string[]) {
  return requestClient.post("/admin/rule/action/delete", { ids });
}

export async function setRuleActionStatusApi(id: string, status: number) {
  return requestClient.post("/admin/rule/action/status", { id, status });
}

export async function getRuleLogListApi(params: {
  eventType?: string;
  matched?: string;
  page?: number;
  pageSize?: number;
  ruleId?: string;
}) {
  return requestClient.get<{ items: RuleApi.LogItem[]; total: number }>("/admin/rule/log/list", {
    params,
  });
}

export async function getRuleIngestLogListApi(params: {
  eventType?: string;
  page?: number;
  pageSize?: number;
  sourceCode?: string;
  status?: string;
}) {
  return requestClient.get<{ items: RuleApi.IngestLogItem[]; total: number }>(
    "/admin/rule/ingest-log/list",
    { params },
  );
}

export async function getRuleOutputLogListApi(params: {
  page?: number;
  pageSize?: number;
  sinkCode?: string;
  sinkType?: string;
  status?: string;
}) {
  return requestClient.get<{ items: RuleApi.OutputLogItem[]; total: number }>(
    "/admin/rule/output-log/list",
    { params },
  );
}

export async function getRuleEventQueueListApi(params: {
  eventType?: string;
  page?: number;
  pageSize?: number;
  status?: string;
}) {
  return requestClient.get<{ items: RuleApi.EventQueueItem[]; total: number }>(
    "/admin/rule/event-queue/list",
    { params },
  );
}

export async function retryRuleEventQueueApi(ids: string[]) {
  return requestClient.post("/admin/rule/event-queue/retry", { ids });
}

export async function getRuleRuntimeStatsApi() {
  return requestClient.get<RuleApi.RuntimeStats>("/admin/rule/runtime/stats");
}
