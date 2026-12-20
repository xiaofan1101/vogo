import { requestClient } from '#/api/request';

export namespace OnlineApi {
  export interface Item {
    userId: string;
    username: string;
    realName: string;
    ip: string;
    location: string;
    browser: string;
    os: string;
    loginTime: string;
  }

  export interface ListResult {
    items: Item[];
    total: number;
  }
}

/** 获取在线用户列表 */
export async function getOnlineListApi() {
  return requestClient.get<OnlineApi.ListResult>('/admin/online/list');
}

/** 按账号踢出，账号的所有会话一并下线。 */
export async function kickOnlineUserApi(userIds: string[]) {
  return requestClient.post('/admin/online/kick', { userIds });
}
