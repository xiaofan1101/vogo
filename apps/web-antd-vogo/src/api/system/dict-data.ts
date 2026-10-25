import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace DictDataApi {
  export interface Item extends AuditInfo {
    id: string;
    dictType: string;
    label: string;
    value: string;
    cssClass: string;
    listClass: string;
    isDefault: boolean;
    status: number;
    sort: number;
    remark: string;
  }
  export interface ListParams {
    createdFrom?: string;
    createdTo?: string;
    value?: string;

    page?: number;
    pageSize?: number;
    dictType?: string;
    label?: string;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    dictType: string;
    label: string;
    value: string;
    cssClass?: string;
    listClass?: string;
    isDefault?: boolean;
    status?: number;
    sort?: number;
    remark?: string;
  }
  export interface TypeOption {
    label: string;
    value: string;
    cssClass: string;
    listClass: string;
  }
}

/** 获取字典数据列表 */
export async function getDictDataListApi(params: DictDataApi.ListParams) {
  return requestClient.get<{ items: DictDataApi.Item[]; total: number }>('/admin/dict-data/list', {
    params,
  });
}

/** 编辑字典数据 */
export async function editDictDataApi(data: DictDataApi.EditParams) {
  return requestClient.post('/admin/dict-data/edit', data);
}

/** 删除字典数据 */
export async function deleteDictDataApi(ids: string[]) {
  return requestClient.post('/admin/dict-data/delete', { ids });
}

/** 设置字典数据状态 */
export async function setDictDataStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/dict-data/status', { ids, status });
}

/** 根据字典类型获取选项列表 */
export async function getDictDataByTypeApi(dictType: string) {
  return requestClient.get<DictDataApi.TypeOption[]>('/admin/dict-data/type', {
    params: { dictType },
  });
}
