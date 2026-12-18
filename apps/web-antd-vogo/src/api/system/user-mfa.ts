import { requestClient } from '#/api/request';

export namespace UserMfaApi {
  /** 当前账号的二次验证状态 */
  export interface Status {
    /** 是否已开启 */
    enabled: boolean;
    /** 账号能否使用二次验证；企业身份源账号为 false */
    available: boolean;
    /** 租户是否要求开启 */
    required: boolean;
    /** 开启时间（UTC，RFC 3339），未开启为空 */
    enabledAt?: string;
    /** 剩余可用的恢复码个数 */
    recoveryCodesRemaining: number;
  }

  /** 绑定用的密钥：otpauth 链接只在浏览器本地生成二维码 */
  export interface Setup {
    otpauthUri: string;
    secret: string;
    issuer: string;
    account: string;
  }

  /** 恢复码，只在这次响应中显示 */
  export interface RecoveryCodes {
    recoveryCodes: string[];
  }
}

/** 查看当前账号的二次验证状态 */
export async function getMfaStatusApi() {
  return requestClient.get<UserMfaApi.Status>('/admin/user/mfa');
}

/** 开始绑定：生成新的密钥，确认一次动态码后才开启 */
export async function setupMfaApi() {
  return requestClient.post<UserMfaApi.Setup>('/admin/user/mfa/setup');
}

/** 确认动态码并开启二次验证，返回 10 个恢复码 */
export async function enableMfaApi(code: string) {
  return requestClient.post<UserMfaApi.RecoveryCodes>('/admin/user/mfa/enable', { code });
}

/** 关闭二次验证：当前密码加上动态码或恢复码 */
export async function disableMfaApi(data: { code: string; password: string }) {
  return requestClient.post('/admin/user/mfa/disable', data);
}

/** 用动态码确认后重新生成恢复码，旧恢复码全部作废 */
export async function regenerateRecoveryCodesApi(code: string) {
  return requestClient.post<UserMfaApi.RecoveryCodes>('/admin/user/mfa/recovery-codes', { code });
}

/** 管理员重置其他账号的二次验证 */
export async function resetUserMfaApi(id: string, password: string) {
  return requestClient.post('/admin/user/mfa/reset', { id, password });
}
