import { requestClient } from "#/api/request";

export namespace RuleApi {
  export interface RuleSetItem {
    code: string;
    createdAt: string;
    id: number;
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
    id?: number;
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
    eventType: string;
    id: number;
    name: string;
    remark: string;
    sourceType: string;
    status: number;
    tenantId: string;
  }

  export interface DataSourceEditParams {
    code: string;
    config?: Record<string, any>;
    eventType: string;
    id?: number;
    name: string;
    remark?: string;
    sourceType: string;
    status?: number;
  }

  export interface IngestTaskItem {
    code: string;
    config?: Record<string, any>;
    createdAt: string;
    eventType: string;
    id: number;
    name: string;
    remark: string;
    sourceCode: string;
    sourceId: number;
    sourceType: string;
    status: number;
    tenantId: string;
  }

  export interface IngestTaskEditParams {
    code: string;
    config?: Record<string, any>;
    eventType?: string;
    id?: number;
    name: string;
    remark?: string;
    sourceId: number;
    status?: number;
  }

  export interface OutputSourceItem {
    code: string;
    config?: Record<string, any>;
    createdAt: string;
    id: number;
    name: string;
    remark: string;
    sinkType: string;
    status: number;
    tenantId: string;
  }

  export interface OutputSourceEditParams {
    code: string;
    config?: Record<string, any>;
    id?: number;
    name: string;
    remark?: string;
    sinkType: string;
    status?: number;
  }

  export interface OutputRouteItem {
    code: string;
    config?: Record<string, any>;
    createdAt: string;
    eventType: string;
    id: number;
    name: string;
    remark: string;
    sinkCode: string;
    sinkId: number;
    sinkType: string;
    status: number;
    tenantId: string;
  }

  export interface OutputRouteEditParams {
    code: string;
    config?: Record<string, any>;
    eventType?: string;
    id?: number;
    name: string;
    remark?: string;
    sinkId: number;
    status?: number;
  }

  export interface ActionInput {
    actionParams?: Record<string, any>;
    actionType: string;
    sort?: number;
    status?: number;
  }

  export interface ActionItem extends ActionInput {
    id: number;
    ruleId: number;
  }

  export interface Item {
    id: number;
    setId: number;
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
    setId?: number;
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
    id?: number;
    name: string;
    priority?: number;
    remark?: string;
    scope?: string;
    setId?: number;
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
    id: number;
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
    id?: number;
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
    id: number;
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
    id?: number;
    paramSchema?: Record<string, string>;
    remark?: string;
    scope?: string;
    status?: number;
    title: string;
  }

  export interface LogItem {
    id: number;
    ruleId: number;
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
    id: number;
    sourceId: number;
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
    id: number;
    sinkId: number;
    sinkCode: string;
    sinkType: string;
    eventType: string;
    payload: string;
    status: string;
    error: string;
    createdAt: string;
  }

  export interface EventQueueItem {
    id: number;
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
  return requestClient.post<{ id: number }>("/admin/rule/data-source/edit", data);
}

export async function deleteRuleDataSourceApi(ids: number[]) {
  return requestClient.post("/admin/rule/data-source/delete", { ids });
}

export async function setRuleDataSourceStatusApi(id: number, status: number) {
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
  keyword?: string;
  page?: number;
  pageSize?: number;
  sourceType?: string;
  status?: number;
}) {
  return requestClient.get<{ items: RuleApi.IngestTaskItem[]; total: number }>(
    "/admin/rule/ingest-task/list",
    { params },
  );
}

export async function editRuleIngestTaskApi(data: RuleApi.IngestTaskEditParams) {
  return requestClient.post<{ id: number }>("/admin/rule/ingest-task/edit", data);
}

export async function deleteRuleIngestTaskApi(ids: number[]) {
  return requestClient.post("/admin/rule/ingest-task/delete", { ids });
}

export async function setRuleIngestTaskStatusApi(id: number, status: number) {
  return requestClient.post("/admin/rule/ingest-task/status", { id, status });
}

export async function testRuleIngestTaskApi(data: {
  config?: Record<string, any>;
  sourceId: number;
}) {
  return requestClient.post<{ message: string; success: boolean }>(
    "/admin/rule/ingest-task/test",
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
  return requestClient.post<{ id: number }>("/admin/rule/output-source/edit", data);
}

export async function deleteRuleOutputSourceApi(ids: number[]) {
  return requestClient.post("/admin/rule/output-source/delete", { ids });
}

export async function setRuleOutputSourceStatusApi(id: number, status: number) {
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

export async function getRuleOutputRouteListApi(params: {
  keyword?: string;
  page?: number;
  pageSize?: number;
  sinkType?: string;
  status?: number;
}) {
  return requestClient.get<{ items: RuleApi.OutputRouteItem[]; total: number }>(
    "/admin/rule/output-route/list",
    { params },
  );
}

export async function editRuleOutputRouteApi(data: RuleApi.OutputRouteEditParams) {
  return requestClient.post<{ id: number }>("/admin/rule/output-route/edit", data);
}

export async function deleteRuleOutputRouteApi(ids: number[]) {
  return requestClient.post("/admin/rule/output-route/delete", { ids });
}

export async function setRuleOutputRouteStatusApi(id: number, status: number) {
  return requestClient.post("/admin/rule/output-route/status", { id, status });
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
  return requestClient.post<{ id: number }>("/admin/rule/set/edit", data);
}

export async function deleteRuleSetApi(ids: number[]) {
  return requestClient.post("/admin/rule/set/delete", { ids });
}

export async function setRuleSetStatusApi(id: number, status: number) {
  return requestClient.post("/admin/rule/set/status", { id, status });
}

export async function getRuleListApi(params: RuleApi.ListParams) {
  return requestClient.get<{ items: RuleApi.Item[]; total: number }>("/admin/rule/list", {
    params,
  });
}

export async function editRuleApi(data: RuleApi.EditParams) {
  return requestClient.post<{ id: number }>("/admin/rule/edit", data);
}

export async function deleteRuleApi(ids: number[]) {
  return requestClient.post("/admin/rule/delete", { ids });
}

export async function setRuleStatusApi(id: number, status: number) {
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
  return requestClient.post<{ id: number }>("/admin/rule/event-schema/edit", data);
}

export async function deleteRuleEventSchemaApi(ids: number[]) {
  return requestClient.post("/admin/rule/event-schema/delete", { ids });
}

export async function setRuleEventSchemaStatusApi(id: number, status: number) {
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
  return requestClient.post<{ id: number }>("/admin/rule/action/edit", data);
}

export async function deleteRuleActionApi(ids: number[]) {
  return requestClient.post("/admin/rule/action/delete", { ids });
}

export async function setRuleActionStatusApi(id: number, status: number) {
  return requestClient.post("/admin/rule/action/status", { id, status });
}

export async function getRuleLogListApi(params: {
  eventType?: string;
  matched?: string;
  page?: number;
  pageSize?: number;
  ruleId?: number;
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

export async function retryRuleEventQueueApi(ids: number[]) {
  return requestClient.post("/admin/rule/event-queue/retry", { ids });
}

export async function getRuleRuntimeStatsApi() {
  return requestClient.get<RuleApi.RuntimeStats>("/admin/rule/runtime/stats");
}
