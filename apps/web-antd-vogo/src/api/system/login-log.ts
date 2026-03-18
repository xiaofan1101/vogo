import { requestClient } from "#/api/request";

export namespace LoginLogApi {
  export interface Item {
    id: number;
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
  return requestClient.get<{ items: LoginLogApi.Item[]; total: number }>("/admin/login-log/list", {
    params,
  });
}

/** 删除登录日志 */
export async function deleteLoginLogApi(ids: number[]) {
  return requestClient.post("/admin/login-log/delete", { ids });
}

/** 清空登录日志 */
export async function cleanLoginLogApi() {
  return requestClient.post("/admin/login-log/clean", {});
}
