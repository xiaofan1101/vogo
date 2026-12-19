import type { ListOrder } from '#/api/core/list';
import type { ListRequestOptions } from '#/api/request';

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
  export interface ListParams extends ListOrder {
    page?: number;
    pageSize?: number;
    username?: string;
    ip?: string;
    status?: number;
    beginTime?: string;
    endTime?: string;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
  }
}

/** 获取登录日志列表 */
export async function getLoginLogListApi(
  params: LoginLogApi.ListParams,
  options?: ListRequestOptions,
) {
  return requestClient.get<{ items: LoginLogApi.Item[]; total: number; totalCapped?: boolean }>(
    '/admin/login-log/list',
    { params, ...options },
  );
}
