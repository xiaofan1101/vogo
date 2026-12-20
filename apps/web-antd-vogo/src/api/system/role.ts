import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';
import { stepUpPost } from '#/api/step-up';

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
  export interface ListParams extends ListOrder {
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
    group?: string;
    allowedModes?: ('editable' | 'hidden' | 'readonly')[];
    fixedReason?: string;
    defaultMode: 'editable' | 'hidden' | 'readonly';
  }

  export interface FieldPermissionResource {
    code: string;
    name: string;
    fields: FieldPermissionField[];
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
  /** 开放 API；serviceName、name 由服务端按界面语言翻译或选好。 */
  export interface OpenAPI {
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

/** 删除角色 */
export async function deleteRoleApi(ids: string[]) {
  return stepUpPost('/admin/role/delete', { ids });
}

/** 设置角色状态 */
export async function setRoleStatusApi(ids: string[], status: number) {
  return stepUpPost('/admin/role/status', { ids, status });
}

/** 把用户加入角色 */
export async function addRoleMembersApi(roleId: string, userIds: string[]) {
  return requestClient.post('/admin/role/members/add', { roleId, userIds });
}

/** 把用户移出角色 */
export async function removeRoleMembersApi(roleId: string, userIds: string[]) {
  return stepUpPost('/admin/role/members/remove', { roleId, userIds });
}

export async function getRoleWorkspaceApi(id?: string): Promise<RoleApi.Workspace> {
  return requestClient.get<RoleApi.Workspace>('/admin/role/workspace', {
    params: { id: id || '0' },
  });
}

export async function createRolePermissionsApi(data: CreatePayload<RoleApi.EditParams>) {
  return stepUpPost('/admin/role/permissions/create', data);
}

export async function updateRolePermissionsApi(data: UpdatePayload<RoleApi.EditParams>) {
  return stepUpPost('/admin/role/permissions/update', data);
}

export interface RoleScopePreview {
  userId: string;
  account: string;
  /** 账号所属部门；操作人看不到所属部门字段时为空串，"0" 表示未分配部门。 */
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
