import { requestClient } from "#/api/request";

export namespace DeptApi {
  export interface Item {
    id: number;
    pid: number;
    name: string;
    leader: string;
    phone: string;
    email: string;
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
    children?: Item[];
  }
  export interface EditParams {
    id?: number;
    pid?: number;
    name: string;
    leader?: string;
    phone?: string;
    email?: string;
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取部门列表 */
export async function getDeptListApi() {
  return requestClient.get<DeptApi.Item[]>("/admin/dept/list");
}

/** 编辑部门 */
export async function editDeptApi(data: DeptApi.EditParams) {
  return requestClient.post("/admin/dept/edit", data);
}

/** 删除部门 */
export async function deleteDeptApi(ids: number[]) {
  return requestClient.post("/admin/dept/delete", { ids });
}
