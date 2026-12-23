import { EXTERNAL_REQUEST_TIMEOUT } from '#/api/external-request';
import { requestClient } from '#/api/request';

export namespace AuthApi {
  /** 登录接口参数 */
  export interface LoginParams {
    /** 图形验证码答案，登录失败较多后要求填写 */
    captchaAnswer?: string;
    /** 图形验证码 ID */
    captchaId?: string;
    password?: string;
    tenantId?: string;
    username?: string;
  }

  /** 登录结果，身份凭据由浏览器管理 */
  export interface LoginResult {
    /** 租户要求开启二次验证而账号尚未绑定，登录后先去绑定 */
    mfaSetupRequired?: boolean;
    /** 第一步认证通过且账号开启了二次验证，要再提交动态码或恢复码 */
    mfaRequired?: boolean;
    /** 二次验证票据，5 分钟内有效 */
    mfaTicket?: string;
    mustChangePassword: boolean;
    /** 本地密码超过有效天数，登录后只能先修改密码 */
    passwordExpired?: boolean;
    tenantId: string;
  }

  /** 找回密码方式：邮件验证码或短信验证码 */
  export type PasswordResetChannel = 'email' | 'sms';

  /** 租户可用的找回方式，只反映通道是否配置好，不含任何账号信息 */
  export interface PasswordResetOptions {
    email: boolean;
    sms: boolean;
  }

  /** 发送验证码的统一结果：无论账号是否存在都相同 */
  export interface PasswordResetSendResult {
    message: string;
    retryAfterSeconds: number;
  }

  export interface PasswordResetSendParams {
    /** 图形验证码答案：每次发送都要填 */
    captchaAnswer: string;
    /** 图形验证码 ID */
    captchaId: string;
    channel: PasswordResetChannel;
    tenantId: string;
    username: string;
  }

  export interface PasswordResetParams {
    invitation?: boolean;
    code: string;
    newPassword: string;
    tenantId: string;
    username: string;
  }

  /** 登录第二步：票据加动态码或恢复码 */
  export interface MfaVerifyParams {
    code: string;
    ticket: string;
  }

  /** 图形验证码 */
  export interface Captcha {
    captchaId: string;
    /** 可直接放进 img src 的 data URL */
    image: string;
  }
}

/**
 * 登录
 */
export async function loginApi(data: AuthApi.LoginParams) {
  return requestClient.post<AuthApi.LoginResult>('/admin/auth/login', data);
}

/**
 * 登录第二步：提交动态码或恢复码建立会话
 */
export async function verifyLoginMfaApi(data: AuthApi.MfaVerifyParams) {
  return requestClient.post<AuthApi.LoginResult>('/admin/auth/mfa/verify', data);
}

/**
 * 获取一张图形验证码：2 分钟内有效，提交一次即作废
 */
export async function getCaptchaApi() {
  return requestClient.get<AuthApi.Captcha>('/captcha');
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
    timeout: EXTERNAL_REQUEST_TIMEOUT,
    withCredentials: true,
  });
}
export function identityCallbackLoginApi(data: { code: string; state: string }) {
  return requestClient.post<AuthApi.LoginResult>('/admin/auth/identity/callback', data, {
    timeout: EXTERNAL_REQUEST_TIMEOUT,
    withCredentials: true,
  });
}

/** 查询租户可用的找回密码方式 */
export async function getPasswordResetOptionsApi(
  tenantId: string,
): Promise<AuthApi.PasswordResetOptions> {
  return requestClient.get<AuthApi.PasswordResetOptions>('/admin/auth/forgot-password/options', {
    params: { tenantId },
  });
}

/** 找回密码第一步：发送验证码 */
export async function sendPasswordResetCodeApi(
  data: AuthApi.PasswordResetSendParams,
): Promise<AuthApi.PasswordResetSendResult> {
  return requestClient.post<AuthApi.PasswordResetSendResult>(
    '/admin/auth/forgot-password/send-code',
    data,
  );
}

/** 找回密码第二步：用验证码设置新密码 */
export async function resetPasswordByCodeApi(data: AuthApi.PasswordResetParams): Promise<void> {
  await requestClient.post('/admin/auth/forgot-password/reset', data);
}
