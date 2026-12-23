import type { AuditInfo } from '#/api/core/audit';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';
import type { ListRequestOptions } from '#/api/request';

import { EXTERNAL_REQUEST_TIMEOUT } from '#/api/external-request';
import { requestClient } from '#/api/request';

export namespace MonitorOperationsApi {
  export type TimeRange = '1h' | '7d' | '24h' | '30d';

  export interface OverviewSummary {
    requestCount: number;
    errorRate: number;
    p95Ms: number;
    slowCount: number;
    activeMemberCount: number;
    onlineAdminCount: number;
    pendingTaskCount: number;
    firingAlertCount: number;
    telemetryDropped: number;
  }

  export interface Overview {
    range: TimeRange;
    since: string;
    until: string;
    summary: OverviewSummary;
    /** Latest sample of each node that reported in the last hour, sorted by node. Every Server samples itself. */
    hosts: HostTrendItem[];
  }

  export interface RequestTrendItem {
    at: string;
    requestCount: number;
    errorCount: number;
    errorRate: number;
    averageMs: number;
    p95Ms: number;
  }

  export interface ModuleItem {
    module: string;
    requestCount: number;
    errorCount: number;
    errorRate: number;
    averageMs: number;
    p95Ms: number;
  }

  export interface SlowRouteItem {
    method: string;
    route: string;
    requestCount: number;
    slowCount: number;
    averageMs: number;
    maximumMs: number;
    p95Ms: number;
  }

  export interface HostTrendItem {
    at: string;
    instanceId: string;
    available: boolean;
    cpuPercent: number;
    memoryPercent: number;
    diskPercent: number;
    processCpuPercent: number;
    processMemory: number;
    databaseAvailable: boolean;
    redisAvailable: boolean;
    message: string;
  }

  export interface AlertRuleItem extends AuditInfo {
    id: string;
    name: string;
    metric: string;
    comparator: string;
    threshold: number;
    windowMinutes: number;
    consecutiveHits: number;
    cooldownSeconds: number;
    channels: string[];
    receivers: string[];
    /** 渠道含机器人时选的告警机器人和另外私信的后台账号。 */
    botIds: string[];
    botUserIds: string[];
    silencedUntil: string;
    status: number;
    remark: string;
  }

  export interface AlertDeliveryItem {
    id: string;
    kind: 'firing' | 'resolved';
    channel: string;
    receiverMasked: string;
    status: string;
    retryCount: number;
    scheduledAt: string;
    sentAt: string;
    error: string;
  }

  export interface AlertIncidentItem {
    id: string;
    ruleId: string;
    ruleName: string;
    metric: string;
    status: string;
    currentValue: number;
    thresholdValue: number;
    startedAt: string;
    lastSeenAt: string;
    acknowledgedBy: string;
    acknowledgedAt: string;
    resolvedBy: string;
    resolvedAt: string;
    occurrenceCount: number;
    summary: string;
    createdAt: string;
    updatedAt: string;
    deliveries: AlertDeliveryItem[];
  }
}

export function getMonitorOverviewApi(range: MonitorOperationsApi.TimeRange) {
  return requestClient.get<MonitorOperationsApi.Overview>('/admin/monitor/overview', {
    params: { range },
  });
}

export function getRequestTrendApi(range: MonitorOperationsApi.TimeRange) {
  return requestClient.get<{ items: MonitorOperationsApi.RequestTrendItem[]; range: string }>(
    '/admin/monitor/requests/trend',
    { params: { range } },
  );
}

export function getRequestModulesApi(range: MonitorOperationsApi.TimeRange) {
  return requestClient.get<{ items: MonitorOperationsApi.ModuleItem[] }>(
    '/admin/monitor/requests/modules',
    { params: { range } },
  );
}

export function getSlowRoutesApi(range: MonitorOperationsApi.TimeRange) {
  return requestClient.get<{ items: MonitorOperationsApi.SlowRouteItem[] }>(
    '/admin/monitor/requests/slow',
    { params: { range } },
  );
}

export function getHostTrendApi(range: MonitorOperationsApi.TimeRange) {
  return requestClient.get<{ items: MonitorOperationsApi.HostTrendItem[]; range: string }>(
    '/admin/monitor/hosts/trend',
    { params: { range } },
  );
}

export function getAlertRuleListApi(params: Record<string, any>) {
  return requestClient.get<{ items: MonitorOperationsApi.AlertRuleItem[]; total: number }>(
    '/admin/monitor/alert-rules/list',
    { params },
  );
}

export function createAlertRuleApi(
  data: CreatePayload<Partial<MonitorOperationsApi.AlertRuleItem>>,
) {
  return requestClient.post<{ id: string }>('/admin/monitor/alert-rules/create', data);
}

export function updateAlertRuleApi(
  data: {
    /** 为 true 时沿用规则现有的接收人，receivers 不填。 */
    keepReceivers?: boolean;
  } & UpdatePayload<Partial<MonitorOperationsApi.AlertRuleItem>>,
) {
  return requestClient.post<{ id: string }>('/admin/monitor/alert-rules/update', data);
}

export function deleteAlertRuleApi(ids: string[]) {
  return requestClient.post('/admin/monitor/alert-rules/delete', { ids });
}

export function setAlertRuleStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/monitor/alert-rules/status', { ids, status });
}

export function silenceAlertRuleApi(ids: string[], until = '') {
  return requestClient.post('/admin/monitor/alert-rules/silence', { ids, until });
}

export function testAlertChannelApi(channel: string, receiver: string) {
  return requestClient.post<{ receiverMasked: string }>(
    '/admin/monitor/alert-rules/test-channel',
    {
      channel,
      receiver,
    },
    { timeout: EXTERNAL_REQUEST_TIMEOUT },
  );
}

export function getAlertIncidentListApi(params: Record<string, any>, options?: ListRequestOptions) {
  return requestClient.get<{
    items: MonitorOperationsApi.AlertIncidentItem[];
    total: number;
    totalCapped?: boolean;
  }>('/admin/monitor/alert-incidents/list', { params, ...options });
}

export function getAlertIncidentDetailApi(id: string) {
  return requestClient.get<{ item: MonitorOperationsApi.AlertIncidentItem }>(
    '/admin/monitor/alert-incidents/detail',
    { params: { id } },
  );
}

export function acknowledgeAlertIncidentApi(ids: string[]) {
  return requestClient.post('/admin/monitor/alert-incidents/acknowledge', { ids });
}

export function resolveAlertIncidentApi(id: string) {
  return requestClient.post('/admin/monitor/alert-incidents/resolve', { id });
}
