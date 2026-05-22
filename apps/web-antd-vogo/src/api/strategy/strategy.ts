import { requestClient } from "#/api/request";

export namespace StrategyApi {
  export interface StrategySetItem {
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

  export interface StrategySetEditParams {
    code: string;
    id?: string;
    name: string;
    remark?: string;
    scene?: string;
    scope?: string;
    sort?: number;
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

  export interface EventSchemaFieldItem {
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
    fields: EventSchemaFieldItem[];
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
    fields: EventSchemaFieldItem[];
    id?: string;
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

export async function getStrategySetListApi(params: {
  keyword?: string;
  page?: number;
  pageSize?: number;
  scene?: string;
  status?: number;
}) {
  return requestClient.get<{ items: StrategyApi.StrategySetItem[]; total: number }>(
    "/admin/strategy/set/list",
    {
      params,
    },
  );
}

export async function editStrategySetApi(data: StrategyApi.StrategySetEditParams) {
  return requestClient.post<{ id: string }>("/admin/strategy/set/edit", data);
}

export async function deleteStrategySetApi(ids: string[]) {
  return requestClient.post("/admin/strategy/set/delete", { ids });
}

export async function setStrategySetStatusApi(id: string, status: number) {
  return requestClient.post("/admin/strategy/set/status", { id, status });
}

export async function getStrategyListApi(params: StrategyApi.ListParams) {
  return requestClient.get<{ items: StrategyApi.Item[]; total: number }>("/admin/strategy/list", {
    params,
  });
}

export async function editStrategyApi(data: StrategyApi.EditParams) {
  return requestClient.post<{ id: string }>("/admin/strategy/edit", data);
}

export async function deleteStrategyApi(ids: string[]) {
  return requestClient.post("/admin/strategy/delete", { ids });
}

export async function setStrategyStatusApi(id: string, status: number) {
  return requestClient.post("/admin/strategy/status", { id, status });
}

export async function testStrategyApi(data: {
  actions?: StrategyApi.ActionInput[];
  conditionExpression: string;
  context?: Record<string, any>;
  eventType?: string;
}) {
  return requestClient.post<{ error: string; matched: boolean }>("/admin/strategy/test", data);
}

export async function getStrategyActionListApi(params?: {
  group?: string;
  keyword?: string;
  status?: number;
}) {
  return requestClient.get<StrategyApi.ActionDefinition[]>("/admin/strategy/action/list", {
    params,
  });
}

export async function editStrategyActionApi(data: StrategyApi.ActionDefinitionEditParams) {
  return requestClient.post<{ id: string }>("/admin/strategy/action/edit", data);
}

export async function deleteStrategyActionApi(ids: string[]) {
  return requestClient.post("/admin/strategy/action/delete", { ids });
}

export async function setStrategyActionStatusApi(id: string, status: number) {
  return requestClient.post("/admin/strategy/action/status", { id, status });
}

export async function getStrategyEventSchemaListApi(params?: {
  eventType?: string;
  keyword?: string;
  status?: number;
}) {
  return requestClient.get<StrategyApi.EventSchemaItem[]>("/admin/strategy/event-schema/list", {
    params,
  });
}

export async function editStrategyEventSchemaApi(data: StrategyApi.EventSchemaEditParams) {
  return requestClient.post<{ id: string }>("/admin/strategy/event-schema/edit", data);
}

export async function deleteStrategyEventSchemaApi(ids: string[]) {
  return requestClient.post("/admin/strategy/event-schema/delete", { ids });
}

export async function setStrategyEventSchemaStatusApi(id: string, status: number) {
  return requestClient.post("/admin/strategy/event-schema/status", { id, status });
}

export async function getStrategyLogListApi(params: {
  eventType?: string;
  matched?: string;
  page?: number;
  pageSize?: number;
  ruleId?: string;
}) {
  return requestClient.get<{ items: StrategyApi.LogItem[]; total: number }>(
    "/admin/strategy/log/list",
    {
      params,
    },
  );
}

export async function getStrategyIngestLogListApi(params: {
  eventType?: string;
  page?: number;
  pageSize?: number;
  sourceCode?: string;
  status?: string;
}) {
  return requestClient.get<{ items: StrategyApi.IngestLogItem[]; total: number }>(
    "/admin/strategy/ingest-log/list",
    { params },
  );
}

export async function getStrategyOutputLogListApi(params: {
  page?: number;
  pageSize?: number;
  sinkCode?: string;
  sinkType?: string;
  status?: string;
}) {
  return requestClient.get<{ items: StrategyApi.OutputLogItem[]; total: number }>(
    "/admin/strategy/output-log/list",
    { params },
  );
}

export async function getStrategyEventQueueListApi(params: {
  eventType?: string;
  page?: number;
  pageSize?: number;
  status?: string;
}) {
  return requestClient.get<{ items: StrategyApi.EventQueueItem[]; total: number }>(
    "/admin/strategy/event-queue/list",
    { params },
  );
}

export async function retryStrategyEventQueueApi(ids: string[]) {
  return requestClient.post("/admin/strategy/event-queue/retry", { ids });
}

export async function getStrategyRuntimeStatsApi() {
  return requestClient.get<StrategyApi.RuntimeStats>("/admin/strategy/runtime/stats");
}
