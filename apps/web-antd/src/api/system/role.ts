import { requestClient } from "#/api/request";

export namespace RoleApi {
  export interface Item {
    id: number;
    name: string;
    code: string;
    dataScope: string;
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
  }
  export interface EditParams {
    id?: number;
    name: string;
    code: string;
    dataScope?: number;
    menuIds?: number[];
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取角色列表 */
export async function getRoleListApi(params: RoleApi.ListParams) {
  return requestClient.get<{ items: RoleApi.Item[]; total: number }>("/admin/role/list", {
    params,
  });
}

/** 编辑角色 */
export async function editRoleApi(data: RoleApi.EditParams) {
  return requestClient.post("/admin/role/edit", data);
}

/** 删除角色 */
export async function deleteRoleApi(ids: number[]) {
  return requestClient.post("/admin/role/delete", { ids });
}

/** 设置角色状态 */
export async function setRoleStatusApi(id: number, status: number) {
  return requestClient.post("/admin/role/status", { id, status });
}

/** 获取角色菜单ID列表 */
export async function getRoleMenuIdsApi(roleId: number) {
  return requestClient.get<number[]>("/admin/role/menu-ids", {
    params: { roleId },
  });
}
