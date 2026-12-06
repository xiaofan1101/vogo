import { requestClient } from '#/api/request';

export namespace OperLogApi {
  export interface Item {
    id: string;
    title: string;
    method: string;
    url: string;
    ip: string;
    userAgent: string;
    requestBody: string;
    responseBody: string;
    /** 改前、改后状态（JSON），业务在修改的同一事务里写入；没有时为空 */
    changeDetail: string;
    status: 1 | 2 | 3;
    duration: number;
    userId: string;
    username: string;
    createdAt: string;
  }
  /** 操作日志的一个模块：编码和按当前语言显示的名称 */
  export interface ModuleOption {
    label: string;
    value: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    /** 模块编码，取值见 getOperLogModulesApi */
    module?: string;
    username?: string;
    status?: number;
    beginTime?: string;
    endTime?: string;
  }
}

/** 获取操作日志列表 */
export async function getOperLogListApi(params: OperLogApi.ListParams) {
  return requestClient.get<{ items: OperLogApi.Item[]; total: number }>('/admin/oper-log/list', {
    params,
  });
}

/** 获取操作日志的全部模块，供按模块筛选 */
export async function getOperLogModulesApi() {
  return requestClient.get<{ items: OperLogApi.ModuleOption[] }>('/admin/oper-log/modules');
}

/** 删除操作日志 */
export async function deleteOperLogApi(ids: string[]) {
  return requestClient.post('/admin/oper-log/delete', { ids });
}

/** 清空操作日志 */
export async function cleanOperLogApi() {
  return requestClient.post('/admin/oper-log/clean', {});
}
