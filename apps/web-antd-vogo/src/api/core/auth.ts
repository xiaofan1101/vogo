import { baseRequestClient, requestClient } from '#/api/request';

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

  export interface RefreshTokenResult {
    data: string;
    status: number;
  }
}

/**
 * 登录
 */
export async function loginApi(data: AuthApi.LoginParams) {
  return requestClient.post<AuthApi.LoginResult>('/admin/auth/login', data);
}

/**
 * 刷新accessToken
 */
export async function refreshTokenApi() {
  const response = await baseRequestClient.post<any>('/admin/auth/refresh', undefined, {
    withCredentials: true,
  });
  return response?.data?.data ?? response?.data ?? response;
}

/**
 * 退出登录
 */
export async function logoutApi() {
  return requestClient.post('/admin/auth/logout', undefined, {
    withCredentials: true,
  });
}

/**
 * 获取用户权限码
 */
export async function getAccessCodesApi() {
  return requestClient.get<string[]>('/admin/auth/codes');
}

export function identityPasswordLoginApi(data: { id: string; password: string; username: string; }) {
  return requestClient.post<AuthApi.LoginResult>('/admin/auth/identity/password', data, {
    withCredentials: true,
  });
}
export function identityCallbackLoginApi(data: { code: string; state: string }) {
  return requestClient.post<AuthApi.LoginResult>('/admin/auth/identity/callback', data, {
    withCredentials: true,
  });
}
