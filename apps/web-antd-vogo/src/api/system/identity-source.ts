import { requestClient } from '#/api/request';
export type IdentityKind =
  | 'authing'
  | 'beisen'
  | 'dingtalk'
  | 'entra'
  | 'feishu'
  | 'google_workspace'
  | 'keycloak'
  | 'lark'
  | 'ldap'
  | 'moka'
  | 'okta'
  | 'wecom';
export interface IdentityConfig {
  kind?: IdentityKind;
  appId?: string;
  secret?: string;
  corpId?: string;
  agentId?: string;
  redirectUrl?: string;
  issuerUrl?: string;
  directoryAppId?: string;
  directorySecret?: string;
  directoryUser?: string;
  ldapUrl?: string;
  tlsMode?: string;
  caPem?: string;
  bindDn?: string;
  userBase?: string;
  userFilter?: string;
  userQuery?: string;
  deptBase?: string;
  groupBase?: string;
  flavor?: string;
  idAttr?: string;
  loginAttr?: string;
  nameAttr?: string;
  emailAttr?: string;
  phoneAttr?: string;
  disabledAttr?: string;
  disabledValue?: string;
  rootIds: string[];
  allowedGroups: string[];
}
export interface IdentitySource {
  id: string;
  version: number;
  name: string;
  kind: IdentityKind;
  status: number;
  config: IdentityConfig;
  autoCreate: boolean;
  syncInterval: number;
  staleSeconds: number;
  maxRevokePercent: number;
  mappings: { externalGroup: string; id?: string; roleId: string }[];
  hasSecret?: boolean;
  hasDirectorySecret?: boolean;
  rootDeptId?: string;
  lastSyncAt?: string;
  lastError?: string;
  boundUsers?: number;
}
export interface IdentityAccount {
  email?: string;
  phone?: string;
  departmentIds?: string[];
  id: string;
  sourceId: string;
  userId?: string;
  externalId: string;
  username: string;
  displayName: string;
  status: string;
  reason: string;
  verifiedAt?: string;
  validUntil?: string;
}
export interface IdentityRun {
  id: string;
  sourceId: string;
  status: string;
  mode: string;
  errorMessage: string;
  createdAt: string;
  summary: Record<string, number>;
}
export interface IdentityItem {
  id: string;
  objectType: string;
  externalId: string;
  name: string;
  action: string;
  reason: string;
}
export interface IdentityProvider {
  id: string;
  name: string;
  kind: IdentityKind;
}
interface Page<T> {
  items: T[];
  total: number;
}
const base = '/admin/identity-source';
export const getIdentitySourcesApi = (params: Record<string, unknown>) =>
  requestClient.get<Page<IdentitySource>>(`${base}/list`, { params });
export const getIdentitySourceApi = (id: string) =>
  requestClient.get<IdentitySource>(`${base}/detail`, { params: { id } });
export const saveIdentitySourceApi = (data: IdentitySource) =>
  requestClient.post<{ id: string }>(`${base}/save`, data);
export const testIdentitySourceApi = (data: { id: string; password?: string; username?: string }) =>
  requestClient.post<{ message: string }>(`${base}/test`, data);
export const previewIdentitySourceApi = (id: string) =>
  requestClient.post<{ id: string }>(`${base}/preview`, { id });
export const applyIdentitySyncApi = (id: string) => requestClient.post(`${base}/apply`, { id });
export const getIdentityAccountsApi = (params: Record<string, unknown>) =>
  requestClient.get<Page<IdentityAccount>>(`${base}/accounts`, { params });
export const bindIdentityAccountApi = (id: string, userId: string) =>
  requestClient.post(`${base}/bind`, { id, userId });
export const revokeIdentityAccountApi = (id: string) =>
  requestClient.post(`${base}/revoke`, { id });
export const getIdentityRunsApi = (params: Record<string, unknown>) =>
  requestClient.get<Page<IdentityRun>>(`${base}/runs`, { params });
export const getIdentityItemsApi = (params: Record<string, unknown>) =>
  requestClient.get<Page<IdentityItem>>(`${base}/items`, { params });
export const getIdentityProvidersApi = () =>
  requestClient.get<IdentityProvider[]>('/admin/auth/identity/providers');
export const authorizeIdentityApi = (id: string) =>
  requestClient.post<{ url: string }>('/admin/auth/identity/authorize', { id });
