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
  return requestClient.get<{ items: LoginLogApi.Item[]; total: number; totalCapped?: boolean }>(
    '/admin/login-log/list',
    {
      params,
    },
  );
}
