import { requestClient } from "#/api/request";

export namespace DictTypeApi {
  export interface Item {
    id: number;
    name: string;
    type: string;
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    name?: string;
    type?: string;
    status?: number;
  }
  export interface EditParams {
    id?: number;
    name: string;
    type: string;
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取字典类型列表 */
export async function getDictTypeListApi(params: DictTypeApi.ListParams) {
  return requestClient.get<{ items: DictTypeApi.Item[]; total: number }>("/admin/dict-type/list", {
    params,
  });
}

/** 编辑字典类型 */
export async function editDictTypeApi(data: DictTypeApi.EditParams) {
  return requestClient.post("/admin/dict-type/edit", data);
}

/** 删除字典类型 */
export async function deleteDictTypeApi(ids: number[]) {
  return requestClient.post("/admin/dict-type/delete", { ids });
}

/** 设置字典类型状态 */
export async function setDictTypeStatusApi(id: number, status: number) {
  return requestClient.post("/admin/dict-type/status", { id, status });
}
