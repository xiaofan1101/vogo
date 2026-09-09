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
  | 'oauth2'
  | 'oidc'
  | 'okta'
  | 'saml'
  | 'wecom';
export interface IdentityFederation {
  authorizationUrl: string;
  tokenUrl: string;
  userInfoUrl: string;
  jwksUrl: string;
  tokenAuthMethod: 'client_secret_basic' | 'client_secret_post' | 'none';
  scopes: string[];
  fields: {
    active: string;
    activeValue: string;
    email: string;
    groups: string;
    name: string;
    phone: string;
    subject: string;
    username: string;
  };
  saml: {
    acsUrl: string;
    certificate: string;
    idpCert: string;
    nameIdFormat: string;
    ssoUrl: string;
  };
}
export interface IdentityOrganization {
  mode: 'independent' | 'mapped';
  rootDeptId: string;
  mappings: { deptId: string; externalId: string }[];
}
export interface IdentityConfig {
  /** 目录来源必须提供完整组织配置，纯登录来源不携带此字段。 */
  organization?: IdentityOrganization;
  departmentAttribute?: string;
  departmentValues?: Record<string, string>;
  federation?: IdentityFederation;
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

export const getIdentityMetadataApi = (id: string) =>
  requestClient.get<{ xml: string }>(`${base}/metadata`, { params: { id } });

export interface EmployeeDepartment {
  identityId: string;
  sourceId: string;
  sourceName: string;
  externalDeptId: string;
  deptId: string;
  deptName: string;
  status: string;
}
export interface Employee {
  id: string;
  version: number;
  primaryIdentityId: string;
  primaryDeptId: string;
  primaryMode: string;
  username: string;
  displayName: string;
  sourceName: string;
  employmentStatus: string;
  userIds: string[];
  departments: EmployeeDepartment[];
}
export interface IdentityOrgUnit {
  externalId: string;
  parentExternalId: string;
  externalName: string;
  deptId: string;
  status: string;
}
export const getEmployeesApi = (params: Record<string, unknown>) =>
  requestClient.get<Page<Employee> & { canManage: boolean }>(`${base}/employees`, { params });
export const setEmployeePrimaryApi = (data: { deptId: string; id: string; version: number }) =>
  requestClient.post(`${base}/employee-primary`, data);
export const associateEmployeeApi = (data: {
  fromId: string;
  fromVersion: number;
  toId: string;
  toVersion: number;
}) => requestClient.post(`${base}/employee-associate`, data);
export const getIdentityOrgUnitsApi = (id: string) =>
  requestClient.get<{ items: IdentityOrgUnit[] }>(`${base}/organization-units`, { params: { id } });
