import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace DictTypeApi {
  export interface Item extends AuditInfo {
    id: string;
    name: string;
    type: string;
    status: number;
    sort: number;
    remark: string;
    /** 内置字典不能删除、改编码或停用 */
    isBuiltin?: boolean;
    /** 继承的平台字典，只读 */
    inherited?: boolean;
  }
  export interface ListParams {
    createdFrom?: string;
    createdTo?: string;

    page?: number;
    pageSize?: number;
    name?: string;
    type?: string;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    name: string;
    type: string;
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取字典类型列表 */
export async function getDictTypeListApi(params: DictTypeApi.ListParams) {
  return requestClient.get<{ items: DictTypeApi.Item[]; total: number }>('/admin/dict-type/list', {
    params,
  });
}

/** 编辑字典类型 */
export async function editDictTypeApi(data: DictTypeApi.EditParams) {
  return requestClient.post('/admin/dict-type/edit', data);
}

/** 删除字典类型 */
export async function deleteDictTypeApi(ids: string[]) {
  return requestClient.post('/admin/dict-type/delete', { ids });
}

/** 设置字典类型状态 */
export async function setDictTypeStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/dict-type/status', { ids, status });
}
