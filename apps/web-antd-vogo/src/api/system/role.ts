import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace RoleApi {
  export interface Item extends AuditInfo {
    id: string;
    name: string;
    code: string;
    isBuiltin: boolean;
    dataScope: number;
    deptIds?: string[];
    fieldPermissions: string[];
    apiPermissions?: string[];
    validFrom?: string;
    validUntil?: string;
    status: number;
    sort: number;
    remark: string;
  }
  export interface ListParams {
    code?: string;
    dataScope?: number;
    createdFrom?: string;
    createdTo?: string;
    page?: number;
    pageSize?: number;
    name?: string;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    name: string;
    code: string;
    dataScope?: number;
    deptIds?: string[];
    fieldPermissions?: string[];
    apiPermissions?: string[];
    version?: string;
    catalogVersion?: string;
    validFrom?: string;
    validUntil?: string;
    menuIds?: string[];
    status?: number;
    sort?: number;
    remark?: string;
  }

  export interface FieldPermissionField {
    sources?: string[];
    code: string;
    name: string;
    sensitive: boolean;
    nameEn?: string;
    group?: string;
    allowedModes?: ('editable' | 'hidden' | 'readonly')[];
    fixedReason?: string;
    defaultMode: 'editable' | 'hidden' | 'readonly';
  }

  export interface FieldPermissionResource {
    code: string;
    name: string;
    fields: FieldPermissionField[];
    nameEn?: string;
    module?: string;
    permissions?: string[];
  }
  export interface PermissionMenu {
    id: string;
    pid: string;
    title: string;
    name: string;
    path: string;
    authCode: string;
    type: number;
    status: number;
    assignable: boolean;
    reason: string;
    readOnly: boolean;
  }
  export interface PermissionDept {
    id: string;
    pid: string;
    name: string;
    assignable: boolean;
  }
  export interface OpenAPI {
    serviceName?: string;
    serviceNameEn?: string;
    registered?: boolean;
    enabled?: boolean;
    code: string;
    service: string;
    name: string;
    nameEn: string;
    method: string;
    path: string;
    kind: string;
    credential: string;
  }
  export interface Workspace {
    canGrantAllData: boolean;
    role: Item;
    menuIds: string[];
    version: string;
    catalogVersion: string;
    menus: PermissionMenu[];
    departments: PermissionDept[];
    fields: FieldPermissionResource[];
    apis: OpenAPI[];
  }
}

/** 获取角色列表 */
export async function getRoleListApi(params: RoleApi.ListParams) {
  return requestClient.get<{ items: RoleApi.Item[]; total: number }>('/admin/role/list', {
    params,
  });
}

/** 编辑角色 */
export async function editRoleApi(data: RoleApi.EditParams) {
  return requestClient.post('/admin/role/edit', data);
}

/** 删除角色 */
export async function deleteRoleApi(ids: string[]) {
  return requestClient.post('/admin/role/delete', { ids });
}

/** 设置角色状态 */
export async function setRoleStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/role/status', { ids, status });
}

/** 获取角色菜单ID列表 */
export async function getRoleMenuIdsApi(roleId: string) {
  const response = await requestClient.get<{ menuIds: string[] }>('/admin/role/menu-ids', {
    params: { roleId },
  });
  return response.menuIds;
}

/** 获取由后端维护的字段权限目录。 */
export async function getFieldPermissionCatalogApi() {
  const response = await requestClient.get<{ resources: RoleApi.FieldPermissionResource[] }>(
    '/admin/role/field-permission/catalog',
  );
  return response.resources;
}

type WorkspaceListKey = 'apis' | 'departments' | 'fields' | 'menuIds' | 'menus';
type WorkspaceResponse = Omit<RoleApi.Workspace, WorkspaceListKey> & {
  [Key in WorkspaceListKey]: null | RoleApi.Workspace[Key];
};

export async function getRoleWorkspaceApi(id?: string): Promise<RoleApi.Workspace> {
  const response = await requestClient.get<WorkspaceResponse>('/admin/role/workspace', {
    params: { id: id || '0' },
  });
  // Older servers serialized empty catalogs as null; views consume array lists.
  return {
    ...response,
    menuIds: response.menuIds ?? [],
    menus: response.menus ?? [],
    departments: response.departments ?? [],
    fields: response.fields ?? [],
    apis: response.apis ?? [],
  };
}

export async function saveRolePermissionsApi(data: RoleApi.EditParams) {
  return requestClient.post('/admin/role/permissions', data);
}

export interface RoleScopePreview {
  userId: string;
  account: string;
  deptId: string;
  currentScope: number;
  currentDeptIds: string[];
  proposedScope: number;
  proposedDeptIds: string[];
  selfIncluded: boolean;
}
export function previewRoleScopeApi(dataScope: number, deptIds: string[], userId?: string) {
  return requestClient.post<RoleScopePreview>('/admin/role/scope-preview', {
    dataScope,
    deptIds,
    userId,
  });
}

export function getAPIRoleOptionsApi() {
  return requestClient.get<{ items: { apiPermissions: string[]; id: string; name: string }[] }>(
    '/admin/role/api-role-options',
  );
}
