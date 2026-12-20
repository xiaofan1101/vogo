import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';

export namespace ConfigCenterApi {
  export interface PageResult<T> {
    items: T[];
    total: number;
  }

  /** 客户端实例列表：总数超过 10000 条时 total 停在 10000，totalCapped 为 true。 */
  export interface InstancePageResult extends PageResult<Instance> {
    totalCapped?: boolean;
  }

  export interface App extends AuditInfo {
    appId: string;
    description: string;
    id: string;
    name: string;
    owner: string;
    status: number;
  }

  export interface Environment {
    appId: string;
    code: string;
    id: string;
    name: string;
    requireApproval: boolean;
    sort: number;
    status: number;
  }

  export interface Cluster {
    code: string;
    dataCenter: string;
    environmentId: string;
    id: string;
    name: string;
    sort: number;
    status: number;
  }

  export interface Namespace {
    appId: string;
    clusterId: string;
    currentGrayReleaseId: string;
    currentReleaseId: string;
    draftVersion: number;
    format: string;
    hasDraftChanges: boolean;
    id: string;
    isPublic: boolean;
    name: string;
    publishedVersion: number;
    remark: string;
    status: number;
    updatedAt: string;
  }

  export interface NamespaceSaveInput {
    clusterId: string;
    format: string;
    id: string;
    isPublic: boolean;
    name: string;
    remark: string;
    status: number;
  }

  export interface NamespaceLink {
    id: string;
    namespaceName: string;
    sourceAppId: string;
    sourceAppName: string;
    sourceNamespaceId: string;
    sourceNamespaceName: string;
    status: number;
    targetClusterId: string;
  }

  export interface Item extends AuditInfo {
    changeType: 'added' | 'modified' | 'none' | 'removed';
    hasValue: boolean;
    id: string;
    isSecret: boolean;
    key: string;
    remark: string;
    status: number;
    value: string;
    valueType: string;
  }

  export interface ItemSyncTarget {
    available: boolean;
    clusterCode: string;
    clusterId: string;
    clusterName: string;
    dataCenter: string;
    environmentCode: string;
    environmentId: string;
    environmentName: string;
    namespaceExists: boolean;
    namespaceId: string;
    unavailableReason: string;
  }

  export interface ItemSyncInput {
    itemIds: string[];
    sourceNamespaceId: string;
    strategy: 'cover' | 'ignore';
    targetClusterIds: string[];
  }

  export interface ImportItem {
    isSecret: boolean;
    key: string;
    remark: string;
    value: string;
    valueType: string;
  }

  export interface GrayRule {
    ips: string[];
    labels: Record<string, string[]>;
  }

  export interface Release {
    appId: string;
    appName: string;
    cluster: string;
    comment: string;
    environment: string;
    grayRule: GrayRule;
    id: string;
    namespace: string;
    namespaceId: string;
    publishedAt: string;
    releaseKey: string;
    releaseType: 'gray' | 'normal' | 'rollback';
    requestedAt: string;
    requestedBy: string;
    requestedName: string;
    reviewedAt: string;
    reviewedBy: string;
    reviewedName: string;
    reviewComment: string;
    status: 'pending' | 'published' | 'rejected' | 'stopped';
    title: string;
    version: number;
  }

  export interface ReleasePageResult extends PageResult<Release> {
    /** 每个命名空间保留的已发布记录条数，更早的自动清理后不能再回滚。 */
    retainedPerNamespace: number;
  }

  export interface ReleaseDiff {
    change: 'added' | 'modified' | 'removed';
    isSecret: boolean;
    key: string;
    newValue: string;
    oldValue: string;
    valueType: string;
  }

  export interface Instance {
    appCode: string;
    appId: string;
    clientIp: string;
    clusterName: string;
    dataCenter: string;
    environmentCode: string;
    id: string;
    keyId: string;
    labels: Record<string, string>;
    lastSeenAt: string;
    namespaceName: string;
    releaseKey: string;
  }

  export interface SearchItem {
    appId: string;
    appName: string;
    cluster: string;
    environment: string;
    isSecret: boolean;
    key: string;
    lastModified: string;
    namespace: string;
    namespaceId: string;
    value: string;
    valueType: string;
  }
}

const base = '/admin/config-center';

export function getConfigAppsApi(params: ListOrder & Record<string, any> = {}) {
  return requestClient.get<ConfigCenterApi.PageResult<ConfigCenterApi.App>>(`${base}/apps`, {
    params,
  });
}

export function createConfigAppApi(data: CreatePayload<Record<string, any>>) {
  return requestClient.post<{ id: string }>(`${base}/apps/create`, data);
}

export function updateConfigAppApi(data: UpdatePayload<Record<string, any>>) {
  return requestClient.post<{ id: string }>(`${base}/apps/update`, data);
}

export function deleteConfigAppApi(ids: string[]) {
  return requestClient.post(`${base}/apps/delete`, { ids });
}

export function setConfigAppStatusApi(ids: string[], status: number) {
  return requestClient.post(`${base}/apps/status`, { ids, status });
}

export function getConfigEnvironmentsApi(appId: string) {
  return requestClient.get<{ items: ConfigCenterApi.Environment[] }>(`${base}/environments`, {
    params: { appId },
  });
}

export function createConfigEnvironmentApi(data: CreatePayload<Record<string, any>>) {
  return requestClient.post<{ id: string }>(`${base}/environments/create`, data);
}

export function updateConfigEnvironmentApi(data: UpdatePayload<Record<string, any>>) {
  return requestClient.post<{ id: string }>(`${base}/environments/update`, data);
}

export function deleteConfigEnvironmentApi(id: string) {
  return requestClient.post(`${base}/environments/delete`, { id });
}

export function getConfigClustersApi(environmentId: string) {
  return requestClient.get<{ items: ConfigCenterApi.Cluster[] }>(`${base}/clusters`, {
    params: { environmentId },
  });
}

export function createConfigClusterApi(data: CreatePayload<Record<string, any>>) {
  return requestClient.post<{ id: string }>(`${base}/clusters/create`, data);
}

export function updateConfigClusterApi(data: UpdatePayload<Record<string, any>>) {
  return requestClient.post<{ id: string }>(`${base}/clusters/update`, data);
}

export function deleteConfigClusterApi(id: string) {
  return requestClient.post(`${base}/clusters/delete`, { id });
}

export function getConfigNamespacesApi(clusterId: string) {
  return requestClient.get<{ items: ConfigCenterApi.Namespace[] }>(`${base}/namespaces`, {
    params: { clusterId },
  });
}

export function createConfigNamespaceApi(data: CreatePayload<ConfigCenterApi.NamespaceSaveInput>) {
  return requestClient.post<{ id: string }>(`${base}/namespaces/create`, data);
}

export function updateConfigNamespaceApi(data: UpdatePayload<ConfigCenterApi.NamespaceSaveInput>) {
  return requestClient.post<{ id: string }>(`${base}/namespaces/update`, data);
}

export function deleteConfigNamespaceApi(id: string) {
  return requestClient.post(`${base}/namespaces/delete`, { id });
}

export function getNamespaceLinksApi(targetClusterId: string) {
  return requestClient.get<{ items: ConfigCenterApi.NamespaceLink[] }>(`${base}/namespace-links`, {
    params: { targetClusterId },
  });
}

export function getPublicNamespacesApi(targetClusterId: string) {
  return requestClient.get<{ items: ConfigCenterApi.NamespaceLink[] }>(
    `${base}/public-namespaces`,
    { params: { targetClusterId } },
  );
}

export function createNamespaceLinkApi(data: CreatePayload<Record<string, any>>) {
  return requestClient.post<{ id: string }>(`${base}/namespace-links/create`, data);
}

export function updateNamespaceLinkApi(data: UpdatePayload<Record<string, any>>) {
  return requestClient.post<{ id: string }>(`${base}/namespace-links/update`, data);
}

export function deleteNamespaceLinkApi(id: string) {
  return requestClient.post(`${base}/namespace-links/delete`, { id });
}

export function getConfigItemsApi(
  namespaceId: string,
  params: ListOrder & { page: number; pageSize: number },
) {
  return requestClient.get<ConfigCenterApi.PageResult<ConfigCenterApi.Item>>(`${base}/items`, {
    params: { ...params, namespaceId },
  });
}

export function createConfigItemApi(data: CreatePayload<Record<string, any>>) {
  return requestClient.post<{ id: string }>(`${base}/items/create`, data);
}

export function updateConfigItemApi(data: UpdatePayload<Record<string, any>>) {
  return requestClient.post<{ id: string }>(`${base}/items/update`, data);
}

export function deleteConfigItemsApi(namespaceId: string, ids: string[]) {
  return requestClient.post(`${base}/items/delete`, { ids, namespaceId });
}

export function setConfigItemStatusApi(ids: string[], status: number) {
  return requestClient.post(`${base}/items/status`, { ids, status });
}

export function getConfigItemSyncTargetsApi(sourceNamespaceId: string) {
  return requestClient.get<{ items: ConfigCenterApi.ItemSyncTarget[] }>(
    `${base}/items/sync-targets`,
    { params: { sourceNamespaceId } },
  );
}

export function syncConfigItemsApi(data: ConfigCenterApi.ItemSyncInput) {
  return requestClient.post<{ changedCount: number; targetCount: number }>(
    `${base}/items/sync`,
    data,
  );
}

export function importConfigItemsApi(
  namespaceId: string,
  items: ConfigCenterApi.ImportItem[],
  replace: boolean,
) {
  return requestClient.post<{ count: number }>(`${base}/items/import`, {
    items,
    namespaceId,
    replace,
  });
}

export function exportConfigItemsApi(namespaceId: string) {
  return requestClient.get<{ items: ConfigCenterApi.ImportItem[] }>(`${base}/items/export`, {
    params: { namespaceId },
  });
}

export function searchConfigItemsApi(params: Record<string, any>) {
  return requestClient.get<ConfigCenterApi.PageResult<ConfigCenterApi.SearchItem>>(
    `${base}/search`,
    { params },
  );
}

export function getConfigReleasesApi(params: Record<string, any>) {
  return requestClient.get<ConfigCenterApi.ReleasePageResult>(`${base}/releases`, { params });
}

export function getConfigReleaseDetailApi(id: string) {
  return requestClient.get<{
    diff: ConfigCenterApi.ReleaseDiff[];
    release: ConfigCenterApi.Release;
  }>(`${base}/releases/detail`, { params: { id } });
}

export function publishConfigApi(data: Record<string, any>) {
  return requestClient.post<{ id: string; status: string }>(`${base}/releases/publish`, data);
}

export function reviewConfigReleaseApi(data: {
  approve: boolean;
  comment?: string;
  releaseId: string;
}) {
  return requestClient.post(`${base}/releases/review`, data);
}

export function rollbackConfigReleaseApi(data: {
  comment?: string;
  releaseId: string;
  title?: string;
}) {
  return requestClient.post<{ id: string; status: string }>(`${base}/releases/rollback`, data);
}

export function stopGrayReleaseApi(releaseId: string) {
  return requestClient.post(`${base}/releases/gray/stop`, { releaseId });
}

export function getConfigInstancesApi(params: Record<string, any>, options?: ListRequestOptions) {
  return requestClient.get<ConfigCenterApi.InstancePageResult>(`${base}/instances`, {
    params,
    ...options,
  });
}
