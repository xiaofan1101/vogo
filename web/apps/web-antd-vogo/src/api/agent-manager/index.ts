import type { AuditInfo } from '#/api/core/audit';
import type { LargeListQuery, ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';
import type { MonitorOperationsApi } from '#/api/monitor/operations';
import type { ListRequestOptions } from '#/api/request';
import type { HostDisk } from '#/components/node-resources/types';

import { requestClient } from '#/api/request';

export namespace AgentManagerApi {
  export type AgentType = 'task';
  export type AgentPackageArch = 'amd64' | 'arm64';
  export type AgentPackageOS = 'darwin' | 'linux' | 'windows';
  export type ChannelType = 'config' | 'control' | 'diagnostic' | 'log' | 'report' | 'task';
  export type EnabledStatus = 'disabled' | 'enabled';
  export type NodeStatus = 'disabled' | 'draining' | 'offline' | 'online' | 'pending' | 'revoked';

  export interface PageParams {
    page?: number;
    pageSize?: number;
  }

  export interface PageResult<T> {
    items: T[];
    total: number;
    /** 诊断样本等大表列表：总数超过 10000 条时为 true，total 停在 10000。 */
    totalCapped?: boolean;
  }

  export interface RuntimeEnvironment extends AuditInfo {
    code: string;
    description: string;
    id: string;
    isDefault: boolean;
    name: string;
    nodeCount: number;
    onlineCount: number;
    status: EnabledStatus;
    tenantId: string;
  }

  export interface PlatformTenantOption {
    id: string;
    name: string;
    status: number;
  }

  export interface RuntimeEnvironmentOption {
    code: string;
    id: string;
    isDefault: boolean;
    name: string;
  }

  export interface RuntimeEnvironmentListParams extends ListOrder, PageParams {
    keyword?: string;
    status?: EnabledStatus;
  }

  export interface RuntimeEnvironmentSaveParams {
    code: string;
    description?: string;
    enabled: boolean;
    id?: string;
    name: string;
  }

  export interface PlatformRuntimeEnvironmentListParams extends RuntimeEnvironmentListParams {
    tenantId: string;
  }

  export interface PlatformRuntimeEnvironmentSaveParams extends RuntimeEnvironmentSaveParams {
    tenantId: string;
  }

  export interface PlatformGatewayCertificateStatus {
    address?: string;
    chainCertificateCount?: number;
    chainVerified: boolean;
    configured: boolean;
    fingerprint?: string;
    notAfter?: string;
    notBefore?: string;
    ready: boolean;
    reason?: string;
    rootFingerprint?: string;
    running: boolean;
    source: string;
    subject?: string;
    trustRequirement?: string;
    trustStatus?: string;
    updatedAt?: string;
  }

  export interface PlatformGatewayCertificateSaveParams {
    certificatePem: string;
    privateKeyPem: string;
  }

  export interface AgentConfiguration extends AuditInfo {
    agentType: AgentType;
    certificateAuthorityId: string;
    certificateValidityDays: number;
    environmentCode: string;
    environmentId: string;
    environmentName: string;
    id: string;
    revision: string;
    status: EnabledStatus;
  }

  export interface ConfigurationListParams extends PageParams {
    agentType?: AgentType;
    environmentId?: string;
    status?: EnabledStatus;
  }

  export interface ConfigurationSaveParams {
    agentType: AgentType;
    certificateAuthorityId: string;
    certificateValidityDays: number;
    enabled: boolean;
    environmentId: string;
    id?: string;
  }

  export interface ConfigurationPackageParams {
    activation: 'pending' | 'ticket';
    arch: AgentPackageArch;
    id: string;
    os: AgentPackageOS;
    validityMinutes: number;
  }

  export interface ConfigurationPackageTarget {
    arch: AgentPackageArch;
    available: boolean;
    fileName?: string;
    os: AgentPackageOS;
    reason?: string;
    templateSha256?: string;
    version?: string;
  }

  export interface ConfigurationPackageReadiness {
    ready: boolean;
    reasons: string[];
    targets: ConfigurationPackageTarget[];
    version?: string;
  }

  export interface ConfigurationPackageDownloadResponse {
    data: Blob;
    headers: Record<string, unknown> & {
      get?: (name: string) => unknown;
    };
  }

  export interface CertificateAuthority extends AuditInfo {
    certificatePem: string;
    environmentCode: string;
    environmentId: string;
    environmentName: string;
    fingerprint: string;
    id: string;
    name: string;
    notAfter: string;
    notBefore: string;
    privateKeyConfigured: boolean;
    serialNumber: string;
    status: 'disabled' | 'enabled' | 'revoked';
  }

  export interface CertificateAuthorityListParams extends ListOrder, PageParams {
    environmentId?: string;
    status?: CertificateAuthority['status'];
  }

  export interface CertificateAuthoritySaveParams {
    certificatePem: string;
    enabled: boolean;
    environmentId: string;
    id?: string;
    name: string;
    privateKeyPem?: string;
  }

  export interface AgentNode extends AuditInfo {
    agentId: string;
    agentType: AgentType;
    arch: string;
    availableSlots: number;
    capabilities: string[];
    certificateFingerprint: string;
    configRevision: string;
    credentialExpiresAt: string;
    /** 所属环境当前启用的配置版本；没有启用的配置为 0。 */
    currentConfigRevision: string;
    /** 管理员要求排空；Agent 停机时自己报的排空只体现在 status。 */
    drainRequested: boolean;
    environmentCode: string;
    environmentId: string;
    environmentName: string;
    hostname: string;
    id: string;
    ip: string;
    labels: Record<string, string>;
    lastSeenAt: string;
    machineId: string;
    name: string;
    os: string;
    registeredAt: string;
    status: NodeStatus;
    totalSlots: number;
    version: string;
  }

  export interface NodeListParams extends ListOrder, PageParams {
    agentType?: AgentType;
    environmentId?: string;
    keyword?: string;
    status?: NodeStatus;
  }

  export interface ChannelConnection {
    channel: ChannelType;
    connected: boolean;
    connectedAt?: string;
    lastSeenAt?: string;
    remoteAddress?: string;
  }

  export interface AgentConnection {
    agentId: string;
    agentType: AgentType;
    certificateFingerprint?: string;
    channels: ChannelConnection[];
    environmentCode: string;
    environmentId: string;
    machineId: string;
    nodeId: string;
    protocolVersion: string;
    serverNode: string;
  }

  export interface DiagnosticSample {
    agentId: string;
    agentName: string;
    agentType: AgentType;
    collectedAt: string;
    cpuPercent: null | number;
    deadLetterItems: number;
    diskFreeBytes: null | string;
    environmentId: string;
    environmentName: string;
    gcPauseNs: string;
    goroutines: number;
    handlerMetrics: null | Record<string, unknown>;
    heapBytes: string;
    id: string;
    memoryBytes: null | string;
    nodeId: string;
    openFds: null | number;
    outboxItems: number;
    queueDepth: number;
    reconnectCount: string;
    runningTasks: number;
    spoolBytes: string;
    unavailableMetrics: string[];
    websocketRttMs: null | string;
  }

  export interface DiagnosticListParams extends LargeListQuery, ListOrder, PageParams {
    agentType?: AgentType;
    collectedFrom?: string;
    collectedTo?: string;
    environmentId?: string;
    nodeId?: string;
  }

  export interface DiagnosticAnalysisParams {
    collectedFrom?: string;
    collectedTo?: string;
    nodeId: string;
  }

  /** 趋势线上的一个点：从 at 起的一段时间里各指标的最大值，采不到的指标为空。 */
  export interface DiagnosticTrendPoint {
    at: string;
    cpuPercent: null | number;
    /** 所在机器的 CPU、内存使用率；cpuPercent、memoryBytes 是 Agent 进程自己的。 */
    hostCpuPercent: null | number;
    hostMemoryPercent: null | number;
    memoryBytes: null | string;
    queueDepth: number;
    websocketRttMs: null | string;
  }

  /** 一个时间段的峰值，没采到的项为空；host 开头的是所在机器的。 */
  export interface NodeTrendPoint {
    at: string;
    goroutines: null | number;
    hostCpuPercent: null | number;
    hostDiskPercent: null | number;
    hostMemoryPercent: null | number;
    processCpuPercent: null | number;
    processMemory: null | string;
  }

  /** 节点最近一次上报的资源情况和趋势，取不到的项为空；从来没有上报过时 collectedAt 为空。 */
  export interface NodeResources {
    collectedAt: string;
    points: NodeTrendPoint[];
    range: MonitorOperationsApi.TimeRange;
    disks: HostDisk[];
    /** 磁盘分区的采集时间，还没采到过时为空。 */
    disksAt: string;
    hostCpuPercent: null | number;
    hostMemoryTotal: null | string;
    hostMemoryUsed: null | string;
    processCpuPercent: null | number;
    processMemory: null | string;
    /** 节点不在线，或者最近一次上报已经过去太久。 */
    stale: boolean;
  }

  /** 一个节点的诊断汇总，由后端在库里算好；范围内没有样本时 recent 和 points 都为空。 */
  export interface DiagnosticAnalysis {
    /** 趋势线上一个点代表的秒数。 */
    bucketSeconds: number;
    /** 范围内第一条样本的重连次数。 */
    firstReconnectCount: string;
    from: string;
    points: DiagnosticTrendPoint[];
    /** 最近 3 条样本，新的在前。 */
    recent: DiagnosticSample[];
    sampleCount: number;
    to: string;
  }
}

const prefix = '/admin/agent-manager';
const platformPrefix = '/admin/platform/agent-manager';

export function getRuntimeEnvironmentsApi(
  params: AgentManagerApi.RuntimeEnvironmentListParams = {},
) {
  return requestClient.get<AgentManagerApi.PageResult<AgentManagerApi.RuntimeEnvironment>>(
    `${prefix}/environments`,
    { params },
  );
}

export function getRuntimeEnvironmentOptionsApi() {
  return requestClient.get<{ items: AgentManagerApi.RuntimeEnvironmentOption[] }>(
    `${prefix}/environments/options`,
  );
}

export function createRuntimeEnvironmentApi(
  data: CreatePayload<AgentManagerApi.RuntimeEnvironmentSaveParams>,
) {
  return requestClient.post<{ id: string }>(`${prefix}/environments/create`, data);
}

export function updateRuntimeEnvironmentApi(
  data: UpdatePayload<AgentManagerApi.RuntimeEnvironmentSaveParams>,
) {
  return requestClient.post<{ id: string }>(`${prefix}/environments/update`, data);
}

export function setRuntimeEnvironmentStatusApi(ids: string[], enabled: boolean) {
  return requestClient.post(`${prefix}/environments/status`, { enabled, ids });
}

export function deleteRuntimeEnvironmentApi(ids: string[]) {
  return requestClient.post(`${prefix}/environments/delete`, { ids });
}

export function getPlatformTenantOptionsApi() {
  return requestClient.get<{ items: AgentManagerApi.PlatformTenantOption[] }>(
    `${platformPrefix}/tenants/options`,
  );
}

export function getPlatformRuntimeEnvironmentsApi(
  params: AgentManagerApi.PlatformRuntimeEnvironmentListParams,
) {
  return requestClient.get<AgentManagerApi.PageResult<AgentManagerApi.RuntimeEnvironment>>(
    `${platformPrefix}/environments`,
    { params },
  );
}

export function createPlatformRuntimeEnvironmentApi(
  data: CreatePayload<AgentManagerApi.PlatformRuntimeEnvironmentSaveParams>,
) {
  return requestClient.post<{ id: string }>(`${platformPrefix}/environments/create`, data);
}

export function updatePlatformRuntimeEnvironmentApi(
  data: UpdatePayload<AgentManagerApi.PlatformRuntimeEnvironmentSaveParams>,
) {
  return requestClient.post<{ id: string }>(`${platformPrefix}/environments/update`, data);
}

export function setPlatformRuntimeEnvironmentStatusApi(
  tenantId: string,
  ids: string[],
  enabled: boolean,
) {
  return requestClient.post(`${platformPrefix}/environments/status`, {
    enabled,
    ids,
    tenantId,
  });
}

export function deletePlatformRuntimeEnvironmentApi(tenantId: string, ids: string[]) {
  return requestClient.post(`${platformPrefix}/environments/delete`, { ids, tenantId });
}

export function getPlatformGatewayCertificateApi() {
  return requestClient.get<AgentManagerApi.PlatformGatewayCertificateStatus>(
    `${platformPrefix}/gateway-certificate`,
  );
}

export function updatePlatformGatewayCertificateApi(
  data: AgentManagerApi.PlatformGatewayCertificateSaveParams,
) {
  return requestClient.post<AgentManagerApi.PlatformGatewayCertificateStatus>(
    `${platformPrefix}/gateway-certificate/update`,
    data,
  );
}

export function getAgentConfigurationsApi(params: AgentManagerApi.ConfigurationListParams = {}) {
  return requestClient.get<AgentManagerApi.PageResult<AgentManagerApi.AgentConfiguration>>(
    `${prefix}/configurations`,
    { params },
  );
}

export function createAgentConfigurationApi(
  data: CreatePayload<AgentManagerApi.ConfigurationSaveParams>,
) {
  return requestClient.post<{ id: string }>(`${prefix}/configurations/create`, data);
}

export function updateAgentConfigurationApi(
  data: UpdatePayload<AgentManagerApi.ConfigurationSaveParams>,
) {
  return requestClient.post<{ id: string }>(`${prefix}/configurations/update`, data);
}

export function setAgentConfigurationStatusApi(ids: string[], enabled: boolean) {
  return requestClient.post(`${prefix}/configurations/status`, { enabled, ids });
}

export function getAgentPackageReadinessApi(id: string) {
  return requestClient.get<AgentManagerApi.ConfigurationPackageReadiness>(
    `${prefix}/configurations/package-readiness`,
    { params: { id } },
  );
}

export function downloadAgentPackageApi(data: AgentManagerApi.ConfigurationPackageParams) {
  return requestClient.download<AgentManagerApi.ConfigurationPackageDownloadResponse>(
    `${prefix}/configurations/package`,
    {
      data,
      method: 'POST',
      responseReturn: 'raw',
    },
  );
}

export function getCertificateAuthoritiesApi(
  params: AgentManagerApi.CertificateAuthorityListParams = {},
) {
  return requestClient.get<AgentManagerApi.PageResult<AgentManagerApi.CertificateAuthority>>(
    `${prefix}/certificate-authorities`,
    { params },
  );
}

export function createCertificateAuthorityApi(
  data: CreatePayload<AgentManagerApi.CertificateAuthoritySaveParams>,
) {
  return requestClient.post<{ id: string }>(`${prefix}/certificate-authorities/create`, data);
}

export function updateCertificateAuthorityApi(
  data: UpdatePayload<AgentManagerApi.CertificateAuthoritySaveParams>,
) {
  return requestClient.post<{ id: string }>(`${prefix}/certificate-authorities/update`, data);
}

export function setCertificateAuthorityStatusApi(ids: string[], enabled: boolean) {
  return requestClient.post(`${prefix}/certificate-authorities/status`, { enabled, ids });
}

export function deleteCertificateAuthorityApi(ids: string[]) {
  return requestClient.post(`${prefix}/certificate-authorities/delete`, { ids });
}

export function getAgentNodesApi(params: AgentManagerApi.NodeListParams = {}) {
  return requestClient.get<AgentManagerApi.PageResult<AgentManagerApi.AgentNode>>(
    `${prefix}/nodes`,
    { params },
  );
}

export async function getAllAgentNodesApi(
  params: Omit<AgentManagerApi.NodeListParams, 'page' | 'pageSize'> = {},
) {
  const items: AgentManagerApi.AgentNode[] = [];
  const pageSize = 200;
  for (let page = 1; ; page += 1) {
    const result = await getAgentNodesApi({ ...params, page, pageSize });
    items.push(...result.items);
    if (result.items.length === 0 || items.length >= result.total) return items;
  }
}

/** 一个 Agent 节点所在机器、进程和磁盘分区的最近数字，以及一段时间的趋势，不分 Agent 类型。 */
export function getAgentNodeResourcesApi(id: string, range: MonitorOperationsApi.TimeRange) {
  return requestClient.get<AgentManagerApi.NodeResources>(`${prefix}/nodes/resources`, {
    params: { id, range },
  });
}

export function setAgentNodeStatusApi(ids: string[], enabled: boolean) {
  return requestClient.post(`${prefix}/nodes/status`, { enabled, ids });
}

export function approveAgentNodeApi(id: string) {
  return requestClient.post(`${prefix}/nodes/approve`, { id });
}

export function drainAgentNodeApi(id: string, draining: boolean) {
  return requestClient.post(`${prefix}/nodes/drain`, { draining, id });
}

export function deleteAgentNodeApi(ids: string[]) {
  return requestClient.post(`${prefix}/nodes/delete`, { ids });
}

/** 查几个 Agent 节点在全部 Server 节点上的连接，一次最多 100 个。 */
export function getAgentConnectionsApi(nodeIds: string[]) {
  return requestClient.get<{ items: AgentManagerApi.AgentConnection[] }>(`${prefix}/connections`, {
    params: { nodeIds },
    paramsSerializer: 'brackets',
  });
}

export function getAgentDiagnosticsApi(
  params: AgentManagerApi.DiagnosticListParams = {},
  options?: ListRequestOptions,
) {
  return requestClient.get<AgentManagerApi.PageResult<AgentManagerApi.DiagnosticSample>>(
    `${prefix}/diagnostics`,
    { params, ...options },
  );
}

export function getAgentDiagnosticAnalysisApi(params: AgentManagerApi.DiagnosticAnalysisParams) {
  return requestClient.get<AgentManagerApi.DiagnosticAnalysis>(`${prefix}/diagnostics/analysis`, {
    params,
  });
}
