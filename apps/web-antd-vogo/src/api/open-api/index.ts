import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';

export interface APIScope {
  configAppId: string;
  configEnvironmentId: string;
  namespaceScopes: string[];
  jobId: string;
}
/** 业务范围里各对象的名称，回显已选项用；对象已删除时为空。 */
export interface APIScopeNames {
  configAppName?: string;
  configEnvironmentName?: string;
  jobName?: string;
}
/** 代码目录里的一个开放接口；serviceName、name 由服务端按界面语言翻译或选好。 */
export interface OpenAPIEndpoint {
  serviceName?: string;
  registered?: boolean;
  enabled?: boolean;
  code: string;
  service: string;
  name: string;
  method: string;
  path: string;
  kind: string;
  credential: string;
}
export interface APIRegistration extends APIScope, APIScopeNames, OpenAPIEndpoint {
  /** 登记的中英文名称原文（没有登记时是内置默认名称），编辑时用；列表显示用服务端按界面语言选好的 name。 */
  nameZh: string;
  nameEn: string;
  id: string;
  status: number;
  authMode: '' | 'public' | 'token';
  publicKey: string;
  /** 开发者可申请：出现在开发者门户的文档和申请清单里。 */
  developerVisible: boolean;
  remark: string;
}

export type APIAppStatus = 'active' | 'disabled' | 'pending' | 'rejected';
export type APIAppOwner = 'developer' | 'tenant';
/** 应用的授权和限制。 */
export interface APIAppGrant extends APIScope {
  apiCodes: string[];
  ipAllowlist: string[];
  ipAllowlistRequired: boolean;
  rateLimitPerMinute: number;
  dailyQuota: number;
}
export interface APIApp extends APIAppGrant, APIScopeNames {
  id: string;
  name: string;
  description: string;
  ownerType: APIAppOwner;
  developerId: string;
  developerName: string;
  status: APIAppStatus;
  pendingApiCodes: string[];
  pendingReason: string;
  pendingAt: string;
  reviewRemark: string;
  reviewedAt: string;
  contactEmail: string;
  activeTokens: number;
  lastUsedAt: string;
  remark: string;
  createdAt: string;
  updatedAt: string;
}
export interface APIDeveloper {
  id: string;
  memberId: string;
  displayName: string;
  contactName: string;
  contactEmail: string;
  website: string;
  status: number;
  memberActive: boolean;
}
export interface APIAppDetail extends APIApp {
  developer: APIDeveloper | null;
}
export interface APIAppListParams {
  keyword?: string;
  ownerType?: APIAppOwner;
  page: number;
  pageSize: number;
  status?: 'requested' | APIAppStatus;
}
export interface APIAppFields extends APIAppGrant {
  name: string;
  description: string;
  contactEmail: string;
  remark: string;
}
export interface APIAppReview extends APIAppGrant {
  id: string;
  approve: boolean;
  reviewRemark: string;
}

/** Token 的实际状态：expiring 是 30 天内到期。 */
export type APITokenState = 'active' | 'disabled' | 'expired' | 'expiring';
export interface APIToken {
  id: string;
  appId: string;
  name: string;
  tokenKey: string;
  status: number;
  state: APITokenState;
  expiresAt: string;
  lastUsedAt: string;
  createdAt: string;
  issuedByMember: boolean;
  remark: string;
}
/** 轮换时旧 Token 的过渡期，最长 30 天；none 表示旧 Token 立即失效。 */
export type APITokenGrace = '1h' | '7d' | '24h' | '30d' | 'none';

export interface APIOption {
  id: string;
  name: string;
}

const base = '/admin/open-api';

export function getManagedAPIsApi() {
  return requestClient.get<{ items: APIRegistration[] }>(`${base}/apis`);
}
export function createManagedAPIApi(data: CreatePayload<Partial<APIRegistration>>) {
  return requestClient.post<{ id: string }>(`${base}/apis/create`, data);
}
export function updateManagedAPIApi(data: UpdatePayload<Partial<APIRegistration>>) {
  return requestClient.post<{ id: string }>(`${base}/apis/update`, data);
}
export function deleteManagedAPIApi(ids: string[]) {
  return requestClient.post(`${base}/apis/delete`, { ids });
}

export function getAPIAppsApi(params: APIAppListParams) {
  return requestClient.get<{ items: APIApp[]; pendingCount: number; total: number }>(
    `${base}/apps`,
    { params },
  );
}
export function getAPIAppDetailApi(id: string) {
  return requestClient.get<APIAppDetail>(`${base}/apps/detail`, { params: { id } });
}
export function createAPIAppApi(data: APIAppFields & { status: 'active' | 'disabled' }) {
  return requestClient.post<{ id: string }>(`${base}/apps/create`, data);
}
export function updateAPIAppApi(data: APIAppFields & { id: string }) {
  return requestClient.post(`${base}/apps/update`, data);
}
export function setAPIAppStatusApi(ids: string[], status: 'active' | 'disabled') {
  return requestClient.post(`${base}/apps/status`, { ids, status });
}
export function deleteAPIAppsApi(ids: string[]) {
  return requestClient.post(`${base}/apps/delete`, { ids });
}
export function reviewAPIAppApi(data: APIAppReview) {
  return requestClient.post(`${base}/apps/review`, data);
}

export function getAppTokensApi(appId: string) {
  return requestClient.get<{ items: APIToken[] }>(`${base}/app-tokens`, { params: { appId } });
}
export function createAppTokenApi(data: {
  appId: string;
  expiresAt: string;
  name: string;
  remark: string;
}) {
  return requestClient.post<{ id: string; token: string }>(`${base}/app-tokens/create`, data);
}
export function rotateAppTokenApi(data: { expiresAt: string; grace: APITokenGrace; id: string }) {
  return requestClient.post<{ token: string }>(`${base}/app-tokens/rotate`, data);
}
export function deleteAppTokensApi(ids: string[]) {
  return requestClient.post(`${base}/app-tokens/delete`, { ids });
}

export function getAPIBindingOptionsApi(kind: string, keyword = '', parentId = '0') {
  return requestClient.get<{ items: APIOption[] }>(`${base}/options`, {
    params: { kind, keyword, parentId },
  });
}

/** 调用结果：ok 放行，denied 被拒，limited 超出额度，error 放行后业务出错。 */
export type APICallResult = 'denied' | 'error' | 'limited' | 'ok';
export interface APICallLog {
  id: string;
  appId: string;
  appName: string;
  tokenKey: string;
  apiCode: string;
  method: string;
  path: string;
  clientIp: string;
  userAgent: string;
  httpStatus: number;
  result: APICallResult;
  reason: string;
  durationMs: number;
  traceId: string;
  createdAt: string;
}
export interface APICallLogParams {
  apiCode?: string;
  appId?: string;
  clientIp?: string;
  /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
  exactTotal?: boolean;
  /** RFC 3339 时间；不传时默认查最近 24 小时。 */
  from?: string;
  page: number;
  pageSize: number;
  reason?: string;
  result?: APICallResult;
  to?: string;
  traceId?: string;
}
/** 一个应用一个接口一天（UTC）的调用次数。 */
export interface APIUsage {
  statDate: string;
  appId: string;
  apiCode: string;
  total: number;
  ok: number;
  denied: number;
  limited: number;
  error: number;
  avgDurationMs: number;
}

export function getAPICallLogsApi(params: APICallLogParams, options?: { signal?: AbortSignal }) {
  return requestClient.get<{ items: APICallLog[]; total: number; totalCapped: boolean }>(
    `${base}/call-logs`,
    { params, ...options },
  );
}
/** from、to 是 UTC 日期（YYYY-MM-DD），最多 400 天。 */
export function getAPIUsageApi(params: { appId?: string; from: string; to: string }) {
  return requestClient.get<{ items: APIUsage[] }>(`${base}/usage`, { params });
}
export function getAPIDocApi(code: string) {
  return requestClient.get<{ markdown: string }>(`${base}/apis/doc`, { params: { code } });
}
