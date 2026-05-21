import { requestClient } from "#/api/request";

export namespace UserApi {
  export interface Item {
    id: string;
    username: string;
    realName: string;
    avatar: string;
    email: string;
    phone: string;
    gender: number;
    deptId: string;
    deptName: string;
    postIds: string;
    roleIds: string[];
    deptScopeIds?: string[];
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    username?: string;
    realName?: string;
    deptId?: string;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    username: string;
    password?: string;
    realName?: string;
    avatar?: string;
    email?: string;
    phone?: string;
    gender?: number;
    deptId?: string;
    postIds?: string;
    roleIds?: string[];
    deptScopeIds?: string[];
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取用户列表 */
export async function getUserListApi(params: UserApi.ListParams) {
  return requestClient.get<{ items: UserApi.Item[]; total: number }>("/admin/user/list", {
    params,
  });
}

/** 编辑用户 */
export async function editUserApi(data: UserApi.EditParams) {
  return requestClient.post("/admin/user/edit", data);
}

/** 删除用户 */
export async function deleteUserApi(ids: string[]) {
  return requestClient.post("/admin/user/delete", { ids });
}

/** 设置用户状态 */
export async function setUserStatusApi(id: string, status: number) {
  return requestClient.post("/admin/user/status", { id, status });
}

/** 重置用户密码 */
export async function resetUserPasswordApi(id: string, password: string) {
  return requestClient.post("/admin/user/reset-password", { id, password });
}

/** 修改当前用户密码 */
export async function changeCurrentUserPasswordApi(data: {
  newPassword: string;
  oldPassword: string;
}) {
  return requestClient.post("/admin/user/change-password", data);
}
