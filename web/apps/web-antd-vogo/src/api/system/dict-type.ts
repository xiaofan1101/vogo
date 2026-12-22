import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';

export namespace DictTypeApi {
  export interface Item extends AuditInfo {
    id: string;
    name: string;
    type: string;
    status: number;
    remark: string;
    /** 内置字典不能删除、改编码或停用 */
    isBuiltin?: boolean;
    /** 继承的平台字典，只读 */
    inherited?: boolean;
  }
  export interface ListParams extends ListOrder {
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
    remark?: string;
  }
  /** 导出文件的内容，导入时原样提交 */
  export interface Transfer {
    dictionaries: TransferType[];
  }
  export interface TransferType {
    type: string;
    name: string;
    status?: number;
    remark?: string;
    items: TransferItem[];
  }
  export interface TransferItem {
    label: string;
    value: string;
    cssClass?: string;
    listClass?: string;
    isDefault?: boolean;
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

/** 新增字典类型 */
export async function createDictTypeApi(data: CreatePayload<DictTypeApi.EditParams>) {
  return requestClient.post('/admin/dict-type/create', data);
}

/** 修改字典类型 */
export async function updateDictTypeApi(data: UpdatePayload<DictTypeApi.EditParams>) {
  return requestClient.post('/admin/dict-type/update', data);
}

/** 删除字典类型 */
export async function deleteDictTypeApi(ids: string[]) {
  return requestClient.post('/admin/dict-type/delete', { ids });
}

/** 设置字典类型状态 */
export async function setDictTypeStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/dict-type/status', { ids, status });
}

/** 导出字典及字典项 */
export async function exportDictTypesApi(ids: string[]) {
  return requestClient.post<DictTypeApi.Transfer>('/admin/dict-type/export', { ids });
}

/** 导入字典及字典项：按编码新建或更新字典，按值新建或更新字典项 */
export async function importDictTypesApi(data: DictTypeApi.Transfer) {
  return requestClient.post<{ items: number; types: number }>('/admin/dict-type/import', data);
}
