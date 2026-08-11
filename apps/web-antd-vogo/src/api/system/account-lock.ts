import { requestClient } from '#/api/request';

export namespace AccountLockApi {
  export interface Item {
    id: string;
    username: string;
    userId: string;
    reason: string;
    expiresAt: string;
    status: number;
    createdAt: string;
  }
}

export async function getAccountLockListApi(params: {
  page: number;
  pageSize: number;
  status?: number;
  username?: string;
}) {
  return requestClient.get<{ items: AccountLockApi.Item[]; total: number }>(
    '/admin/account-lock/list',
    { params },
  );
}

export async function unlockAccountApi(id: string) {
  return requestClient.post('/admin/account-lock/unlock', { id });
}
