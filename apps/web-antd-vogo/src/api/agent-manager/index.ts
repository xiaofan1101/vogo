import { requestClient } from '#/api/request';

export namespace AgentManagerApi {
  export type AgentType = 'task';
  export type ChannelType = 'config' | 'control' | 'diagnostic' | 'log' | 'report' | 'task';
  export type EnabledStatus = 'disabled' | 'enabled';
  export type SecretProvider =
    | 'alibaba'
    | 'aws'
    | 'azure'
    | 'gcp'
    | 'huawei'
    | 'plaintext'
    | 'tencent';
  export type NodeStatus = 'disabled' | 'draining' | 'offline' | 'online' | 'pending' | 'revoked';

  export interface PageParams {
    page?: number;
    pageSize?: number;
  }

  export interface PageResult<T> {
    items: T[];
    total: number;
  }

  export interface RuntimeEnvironment {
    code: string;
    description: string;
    id: string;
    isDefault: boolean;
    name: string;
    nodeCount: number;
    onlineCount: number;
    status: EnabledStatus;
    tenantId: string;
    updatedAt: string;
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

  export interface RuntimeEnvironmentListParams extends PageParams {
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

  export interface AgentConfiguration {
    agentType: AgentType;
    certificateAuthorityId: string;
    certificateValidityDays: number;
    environmentCode: string;
    environmentId: string;
    environmentName: string;
    id: string;
    revision: string;
    secretSettings: SecretSetting[];
    status: EnabledStatus;
    updatedAt: string;
  }

  export interface SecretSetting {
    algorithm?: string;
    authConfigured: boolean;
    authMethod?: string;
    ciphertext?: string;
    configured: boolean;
    endpoint?: string;
    key: string;
    keyId?: string;
    keyVersion?: string;
    provider: SecretProvider;
    region?: string;
    vaultUrl?: string;
  }

  export interface SecretSettingSaveParams extends SecretSetting {
    authConfig?: Record<string, string>;
    value?: string;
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
    secretSettings: SecretSettingSaveParams[];
  }

  export interface CertificateAuthority {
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
    updatedAt: string;
  }

  export interface CertificateAuthorityListParams extends PageParams {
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

  export interface AgentNode {
    agentId: string;
    agentType: AgentType;
    arch: string;
    availableSlots: number;
    capabilities: string[];
    certificateFingerprint: string;
    configRevision: string;
    credentialExpiresAt: string;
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
    updatedAt: string;
    version: string;
  }

  export interface NodeListParams extends PageParams {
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
    protocolVersion: string;
    serverNode: string;
  }

  export interface DiagnosticSample {
    agentId: string;
    agentName: string;
    agentType: AgentType;
    collectedAt: string;
    cpuPercent: number;
    deadLetterItems: number;
    diskFreeBytes: string;
    environmentId: string;
    environmentName: string;
    gcPauseNs: string;
    goroutines: number;
    handlerMetrics: Record<string, unknown>;
    heapBytes: string;
    id: string;
    memoryBytes: string;
    nodeId: string;
    openFds: number;
    outboxItems: number;
    queueDepth: number;
    reconnectCount: string;
    runningTasks: number;
    spoolBytes: string;
    websocketRttMs: string;
  }

  export interface DiagnosticListParams extends PageParams {
    agentType?: AgentType;
    collectedFrom?: string;
    collectedTo?: string;
    environmentId?: string;
    nodeId?: string;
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

export function saveRuntimeEnvironmentApi(data: AgentManagerApi.RuntimeEnvironmentSaveParams) {
  return requestClient.post<{ id: string }>(`${prefix}/environments/save`, data);
}

export function setRuntimeEnvironmentStatusApi(id: string, enabled: boolean) {
  return requestClient.post(`${prefix}/environments/status`, { enabled, id });
}

export function deleteRuntimeEnvironmentApi(id: string) {
  return requestClient.post(`${prefix}/environments/delete`, { id });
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

export function savePlatformRuntimeEnvironmentApi(
  data: AgentManagerApi.PlatformRuntimeEnvironmentSaveParams,
) {
  return requestClient.post<{ id: string }>(`${platformPrefix}/environments/save`, data);
}

export function setPlatformRuntimeEnvironmentStatusApi(
  tenantId: string,
  id: string,
  enabled: boolean,
) {
  return requestClient.post(`${platformPrefix}/environments/status`, {
    enabled,
    id,
    tenantId,
  });
}

export function deletePlatformRuntimeEnvironmentApi(tenantId: string, id: string) {
  return requestClient.post(`${platformPrefix}/environments/delete`, { id, tenantId });
}

export function getAgentConfigurationsApi(params: AgentManagerApi.ConfigurationListParams = {}) {
  return requestClient.get<AgentManagerApi.PageResult<AgentManagerApi.AgentConfiguration>>(
    `${prefix}/configurations`,
    { params },
  );
}

export function saveAgentConfigurationApi(data: AgentManagerApi.ConfigurationSaveParams) {
  return requestClient.post<{ id: string }>(`${prefix}/configurations/save`, data);
}

export function issueAgentEnrollmentTicketApi(id: string, validityMinutes: number) {
  return requestClient.post<{ expiresAt: string; token: string }>(
    `${prefix}/configurations/enrollment-ticket`,
    { id, validityMinutes },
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

export function saveCertificateAuthorityApi(data: AgentManagerApi.CertificateAuthoritySaveParams) {
  return requestClient.post<{ id: string }>(`${prefix}/certificate-authorities/save`, data);
}

export function setCertificateAuthorityStatusApi(id: string, enabled: boolean) {
  return requestClient.post(`${prefix}/certificate-authorities/status`, { enabled, id });
}

export function deleteCertificateAuthorityApi(id: string) {
  return requestClient.post(`${prefix}/certificate-authorities/delete`, { id });
}

export function getAgentNodesApi(params: AgentManagerApi.NodeListParams = {}) {
  return requestClient.get<AgentManagerApi.PageResult<AgentManagerApi.AgentNode>>(
    `${prefix}/nodes`,
    { params },
  );
}

export function setAgentNodeStatusApi(id: string, enabled: boolean) {
  return requestClient.post(`${prefix}/nodes/status`, { enabled, id });
}

export function approveAgentNodeApi(id: string) {
  return requestClient.post(`${prefix}/nodes/approve`, { id });
}

export function drainAgentNodeApi(id: string, draining: boolean) {
  return requestClient.post(`${prefix}/nodes/drain`, { draining, id });
}

export function deleteAgentNodeApi(id: string) {
  return requestClient.post(`${prefix}/nodes/delete`, { id });
}

export function getAgentConnectionsApi() {
  return requestClient.get<{ items: AgentManagerApi.AgentConnection[] }>(`${prefix}/connections`);
}

export function getAgentDiagnosticsApi(params: AgentManagerApi.DiagnosticListParams = {}) {
  return requestClient.get<AgentManagerApi.PageResult<AgentManagerApi.DiagnosticSample>>(
    `${prefix}/diagnostics`,
    { params },
  );
}
