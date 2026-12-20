import { requestClient } from '#/api/request';

export namespace AccountPreferencesApi {
  /** 与默认值不同的偏好设置项，结构同偏好设置；为空表示全部使用默认值。 */
  export type Diff = Record<string, unknown>;

  export interface Result {
    preferences: Diff | null;
  }
}

/** 当前账号保存的偏好设置 */
export async function getAccountPreferencesApi() {
  return requestClient.get<AccountPreferencesApi.Result>('/admin/user/preferences');
}

/** 保存当前账号的偏好设置；只传与默认值不同的项 */
export async function updateAccountPreferencesApi(preferences: AccountPreferencesApi.Diff) {
  return requestClient.post('/admin/user/preferences', { preferences });
}
