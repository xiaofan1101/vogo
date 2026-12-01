import { requestClient } from '#/api/request';

export namespace AuthApi {
  /** 登录接口参数 */
  export interface LoginParams {
    password?: string;
    tenantId?: string;
    username?: string;
  }

  /** 登录接口返回值 */
  export interface LoginResult {
    accessToken: string;
    mustChangePassword: boolean;
    tenantId: string;
  }
}

/**
 * 登录
 */
export async function loginApi(data: AuthApi.LoginParams) {
  return requestClient.post<AuthApi.LoginResult>('/admin/auth/login', data);
}

/**
 * 退出登录
 */
export async function logoutApi() {
  return requestClient.post('/admin/auth/logout');
}

/**
 * 锁屏解锁：由服务端核对当前账号的登录密码，密码不对时请求失败。
 */
export async function unlockScreenApi(password: string): Promise<void> {
  await requestClient.post('/admin/auth/unlock', { password });
}

/**
 * 获取用户权限码
 */
export async function getAccessCodesApi() {
  return requestClient.get<string[]>('/admin/auth/codes');
}

export function identityPasswordLoginApi(data: { id: string; password: string; username: string }) {
  return requestClient.post<AuthApi.LoginResult>('/admin/auth/identity/password', data, {
    withCredentials: true,
  });
}
export function identityCallbackLoginApi(data: { code: string; state: string }) {
  return requestClient.post<AuthApi.LoginResult>('/admin/auth/identity/callback', data, {
    withCredentials: true,
  });
}
