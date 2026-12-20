import type { ListOrder } from '#/api/core/list';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';

export namespace LoginLogApi {
  export type Reason = 'both' | 'device' | 'location';
  export type Scope = 'admin' | 'member';
  export type Alert = Pick<
    Item,
    'browser' | 'id' | 'ip' | 'location' | 'loginTime' | 'os' | 'username'
  > & { accountId: string; alertReason: Reason };
  export interface AlertPage {
    items: Alert[];
    total: number;
    totalCapped: boolean;
    accountCount?: number;
    deviceCount: number;
    locationCount: number;
    bothCount: number;
  }

  export interface Item {
    alertReason?: '' | Reason;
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
    alertReason?: Reason;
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

export function getLoginAlertsApi(
  scope: LoginLogApi.Scope,
  params: Pick<
    LoginLogApi.ListParams,
    'alertReason' | 'beginTime' | 'endTime' | 'ip' | 'page' | 'pageSize' | 'username'
  >,
) {
  return requestClient.get<LoginLogApi.AlertPage>(
    scope === 'admin' ? '/admin/login-log/alerts' : '/admin/member/login-log/alerts',
    { params },
  );
}
