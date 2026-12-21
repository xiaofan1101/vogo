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
  /** 角色授权里可选的部门；assignable 表示部门连同全部下级都在操作人范围内，可以授出。 */
  export interface PermissionDept {
    id: string;
    pid: string;
    name: string;
    assignable: boolean;
    hasChildren: boolean;
    /** 搜索和按编号查询时返回：操作人能看到的各级上级，从顶层到直接上级。 */
    treePath?: { id: string; name: string }[];
  }
  export interface DepartmentParams {
    pid?: string;
    ids?: string[];
    keyword?: string;
    page?: number;
    pageSize?: number;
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

/** 角色授权按上级分批查询可授权的部门 */
export function getRoleDepartmentsApi(params: RoleApi.DepartmentParams) {
  return requestClient.get<{ items: RoleApi.PermissionDept[]; total: number }>(
    '/admin/role/departments',
    { params, paramsSerializer: 'brackets' },
  );
}

/** 预览里的部门：tenant 全部数据，base 按基础范围，extra 按补充部门，outside 不在范围内。 */
export interface RoleScopePreviewDept {
  id: string;
  name: string;
  reason: 'base' | 'extra' | 'outside' | 'tenant';
}
/** 只返回部门数和按排序的前 100 个部门，不返回部门的完整编号集合。 */
export interface RoleScopePreview {
  userId: string;
  account: string;
  /** 账号所属部门；操作人看不到所属部门字段时为空串，"0" 表示未分配部门。 */
  deptId: string;
  /** 账号所属部门的名称；部门不在操作人范围内时为空串。 */
  deptName: string;
  currentScope: number;
  proposedScope: number;
  /** 角色生效后能看到的部门数，只算操作人范围内的。 */
  proposedDeptTotal: number;
  departments: RoleScopePreviewDept[];
  /** departments 所属清单的总数。 */
  departmentTotal: number;
  selfIncluded: boolean;
}
export function previewRoleScopeApi(
  dataScope: number,
  deptIds: string[],
  options: { includeOutside?: boolean; userId?: string } = {},
) {
  return requestClient.post<RoleScopePreview>('/admin/role/scope-preview', {
    dataScope,
    deptIds,
    ...options,
  });
}
