import { requestClient } from '#/api/request';

export type RoleEffectiveStatus = 'active' | 'disabled' | 'expired' | 'notStarted';

export namespace RoleApi {
  export interface Item {
    id: string;
    name: string;
    code: string;
    isBuiltin: boolean;
    dataScope: number;
    deptIds?: string[];
    fieldPermissions: string[];
    validFrom?: string;
    validUntil?: string;
    effectiveStatus?: RoleEffectiveStatus;
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    name?: string;
    status?: number;
    effectiveStatus?: RoleEffectiveStatus;
  }
  export interface EditParams {
    id?: string;
    name: string;
    code: string;
    dataScope?: number;
    deptIds?: string[];
    fieldPermissions?: string[];
    validFrom?: string;
    validUntil?: string;
    menuIds?: string[];
    status?: number;
    sort?: number;
    remark?: string;
  }

  export interface FieldPermissionField {
    code: string;
    name: string;
    sensitive: boolean;
    defaultMode: 'editable' | 'hidden' | 'readonly';
  }

  export interface FieldPermissionResource {
    code: string;
    name: string;
    fields: FieldPermissionField[];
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
export async function setRoleStatusApi(id: string, status: number) {
  return requestClient.post('/admin/role/status', { id, status });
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
