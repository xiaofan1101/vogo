import type { RoleApi } from '#/api/system/role';

import { requestClient } from '#/api/request';
export interface APIScope {
  configAppId: string;
  configEnvironmentId: string;
  namespaceScopes: string[];
  jobId: string;
}
export interface APIGroup {
  id: string;
  code: string;
  name: string;
  nameEn: string;
  status: number;
  sort: number;
  remark: string;
  apiCount: number;
}
export interface APIRegistration extends APIScope, RoleApi.OpenAPI {
  id: string;
  groupId: string;
  groupName: string;
  groupStatus: number;
  status: number;
  authMode: '' | 'public' | 'token';
  publicKey: string;
  remark: string;
}
export interface APIToken extends APIScope {
  id: string;
  name: string;
  tokenKey: string;
  roleId: string;
  roleName: string;
  status: number;
  expiresAt: string;
  lastUsedAt: string;
  createdAt: string;
  remark: string;
}
export interface APIOption {
  id: string;
  name: string;
}
const base = '/admin/open-api';
export function getManagedAPIsApi() {
  return requestClient.get<{ items: APIRegistration[] }>(`${base}/apis`);
}
export function getAPIGroupsApi() {
  return requestClient.get<{ items: APIGroup[] }>(`${base}/groups`);
}
export function saveManagedAPIApi(data: Partial<APIRegistration>) {
  return requestClient.post<{ id: string }>(`${base}/apis/save`, data);
}
export function saveAPIGroupApi(data: Partial<APIGroup>) {
  return requestClient.post<{ id: string }>(`${base}/groups/save`, data);
}
export function deleteManagedAPIApi(id: string) {
  return requestClient.post(`${base}/apis/delete`, { id });
}
export function deleteAPIGroupApi(id: string) {
  return requestClient.post(`${base}/groups/delete`, { id });
}
export function getAPITokensApi(params: { keyword: string; page: number; pageSize: number }) {
  return requestClient.get<{ items: APIToken[]; total: number }>(`${base}/tokens`, { params });
}
export function saveAPITokenApi(data: Partial<APIToken>) {
  return requestClient.post<{ id: string; token?: string }>(`${base}/tokens/save`, data);
}
export function rotateAPITokenApi(id: string) {
  return requestClient.post<{ token: string }>(`${base}/tokens/rotate`, { id });
}
export function deleteAPITokenApi(id: string) {
  return requestClient.post(`${base}/tokens/delete`, { id });
}
export function getAPIBindingOptionsApi(kind: string, keyword = '', parentId = '0') {
  return requestClient.get<{ items: APIOption[] }>(`${base}/options`, {
    params: { kind, keyword, parentId },
  });
}
