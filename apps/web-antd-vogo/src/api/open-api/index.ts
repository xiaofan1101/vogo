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
export async function getManagedAPIsApi() {
  const result = await requestClient.get<{ items: APIRegistration[] | null }>(`${base}/apis`);
  return { ...result, items: result.items ?? [] };
}
export async function getAPIGroupsApi() {
  const result = await requestClient.get<{ items: APIGroup[] | null }>(`${base}/groups`);
  return { ...result, items: result.items ?? [] };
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
export async function getAPITokensApi(params: { keyword: string; page: number; pageSize: number }) {
  const result = await requestClient.get<{ items: APIToken[] | null; total: number }>(
    `${base}/tokens`,
    { params },
  );
  return { ...result, items: result.items ?? [] };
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
export async function getAPIBindingOptionsApi(kind: string, keyword = '', parentId = '0') {
  const result = await requestClient.get<{ items: APIOption[] | null }>(`${base}/options`, {
    params: { kind, keyword, parentId },
  });
  return { ...result, items: result.items ?? [] };
}
