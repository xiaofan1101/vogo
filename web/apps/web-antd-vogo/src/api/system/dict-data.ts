import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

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
  export interface ListParams extends ListOrder {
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
  /** 页面下拉框和标签使用的字典项；以 dict. 开头的标签按界面语言翻译。 */
  export interface DictOption {
    label: string;
    value: string;
    cssClass: string;
    listClass: string;
    isDefault: boolean;
  }
}

/** 获取字典数据列表 */
export async function getDictDataListApi(params: DictDataApi.ListParams) {
  return requestClient.get<{
    builtin?: boolean;
    inherited?: boolean;
    items: DictDataApi.Item[];
    total: number;
  }>('/admin/dict-data/list', {
    params,
  });
}

/** 新增字典数据 */
export async function createDictDataApi(data: CreatePayload<DictDataApi.EditParams>) {
  return requestClient.post('/admin/dict-data/create', data);
}

/** 修改字典数据 */
export async function updateDictDataApi(data: UpdatePayload<DictDataApi.EditParams>) {
  return requestClient.post('/admin/dict-data/update', data);
}

/** 删除字典数据 */
export async function deleteDictDataApi(ids: string[]) {
  return requestClient.post('/admin/dict-data/delete', { ids });
}

/** 设置字典数据状态 */
export async function setDictDataStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/dict-data/status', { ids, status });
}

/** 获取字典选项，登录即可读取；租户没有的字典继承平台字典 */
export async function getDictOptionsApi(types: string[]) {
  return requestClient.get<{ items: Record<string, DictDataApi.DictOption[]> }>(
    '/admin/dict-data/options',
    { params: { types: types.join(',') } },
  );
}
