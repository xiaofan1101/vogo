import type { RoleApi } from '#/api/system/role';

import { requestClient } from '#/api/request';
export interface APIScope {
  configAppId: string;
  configEnvironmentId: string;
  namespaceScopes: string[];
  jobId: string;
}
export interface APIRegistration extends APIScope, RoleApi.OpenAPI {
  /** 登记的中英文名称原文（没有登记时是内置默认名称），编辑时用；列表显示用服务端按界面语言选好的 name。 */
  nameZh: string;
  nameEn: string;
  id: string;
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
export function saveManagedAPIApi(data: Partial<APIRegistration>) {
  return requestClient.post<{ id: string }>(`${base}/apis/save`, data);
}
export function deleteManagedAPIApi(ids: string[]) {
  return requestClient.post(`${base}/apis/delete`, { ids });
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
export function deleteAPITokenApi(ids: string[]) {
  return requestClient.post(`${base}/tokens/delete`, { ids });
}
export function getAPIBindingOptionsApi(kind: string, keyword = '', parentId = '0') {
  return requestClient.get<{ items: APIOption[] }>(`${base}/options`, {
    params: { kind, keyword, parentId },
  });
}
