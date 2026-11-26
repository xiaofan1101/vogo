import { requestClient } from '#/api/request';

export namespace LoginLogApi {
  export interface Item {
    id: string;
    username: string;
    ip: string;
    location: string;
    browser: string;
    os: string;
    status: number;
    msg: string;
    loginTime: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    username?: string;
    ip?: string;
    status?: number;
    beginTime?: string;
    endTime?: string;
  }
}

/** 获取登录日志列表 */
export async function getLoginLogListApi(params: LoginLogApi.ListParams) {
  return requestClient.get<{ items: LoginLogApi.Item[]; total: number }>('/admin/login-log/list', {
    params,
  });
}

/** 删除或清空登录日志的结果：失败锁定统计期内的失败记录不能删除，计入 retained。 */
export interface LoginLogRemovalResult {
  deleted: number;
  retained: number;
}

/** 删除登录日志 */
export async function deleteLoginLogApi(ids: string[]) {
  return requestClient.post<LoginLogRemovalResult>('/admin/login-log/delete', { ids });
}

/** 清空登录日志 */
export async function cleanLoginLogApi() {
  return requestClient.post<LoginLogRemovalResult>('/admin/login-log/clean', {});
}
