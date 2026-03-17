import { requestClient } from "#/api/request";

export namespace OnlineApi {
  export interface Item {
    userId: string;
    username: string;
    ip: string;
    loginTime: string;
  }
}

/** 获取在线用户列表 */
export async function getOnlineListApi() {
  return requestClient.get<OnlineApi.Item[]>("/admin/online/list");
}

/** 强退用户 */
export async function kickOnlineUserApi(userId: string) {
  return requestClient.post("/admin/online/kick", { userId });
}
