import { request } from './api';

export interface AuthProvider {
  id: string;
  provider: string;
  scenes: string[];
  allowRegistration: boolean;
  migrationUntil?: string;
}
export interface AuthOptions {
  providers: AuthProvider[];
  sms: boolean;
  smsRegistration: boolean;
  allowedPrefixes: string[];
}
/** 短信、第三方、扫码登录及二次验证的结果；status 为 authenticated 时带 accessToken。 */
export interface AuthResult {
  status: string;
  accessToken?: string;
  tenantId?: string;
  memberId?: string;
  username?: string;
  nickname?: string;
  /** 这次登录恢复了本人注销的账号。 */
  restored?: boolean;
  grant?: string;
  flowId?: string;
  /** status 为 mfa_required 时返回：会员开启了二次验证，凭它和动态码调用 /member/mfa/verify 完成登录。 */
  mfaTicket?: string;
}
/** 本人的二次验证状态。 */
export interface MfaStatus {
  required: boolean;
  enabled: boolean;
  recoveryCodesLeft: number;
}
/** 开始绑定验证器：otpauthUri 用于扫码，secret 可手动输入验证器，只在这次响应里出现。 */
export interface MfaSetup {
  otpauthUri: string;
  secret: string;
  issuer: string;
  account: string;
}
/** 开启或重新生成后返回的恢复码明文，只显示这一次。 */
export interface MfaRecoveryCodes {
  recoveryCodes: string[];
}
export interface QRState {
  id: string;
  scanUrl?: string;
  displayCode: string;
  status: string;
  expiresIn: number;
  origin: string;
}
export interface SecurityInfo {
  hasLocalPassword: boolean;
  phoneId: string;
  phone: string;
  identities: {
    available: boolean;
    id: string;
    name: string;
    provider: string;
    providerId: string;
    status: string;
  }[];
}
export interface PendingAuth {
  flowId: string;
  verifier: string;
  purpose: string;
  action: string;
  grant?: string;
  target?: string;
  createdAt: number;
}

export function authPost<T>(path: string, body: Record<string, unknown>, headers?: HeadersInit) {
  return request<T>(`/member/${path}`, { method: 'POST', body: JSON.stringify(body), headers });
}
export const getAuthOptionsApi = () => request<AuthOptions>('/member/auth/options');
export const getSecurityApi = () => request<SecurityInfo>('/member/security');
export const logoutApi = () => authPost('logout', {});
/** 二次验证票据失效（超过 5 分钟、试错 5 次或账号状态变了）的报错编码：要回到第一步重新登录。 */
export const MFA_TICKET_INVALID = 'member_auth.mfa_ticket_invalid';
/** 登录第二步：第一步返回的票据，加验证器里的 6 位动态码或一个恢复码。 */
export const verifyMfaApi = (ticket: string, code: string) =>
  authPost<AuthResult>('mfa/verify', { ticket, code });
export const getMfaStatusApi = () => request<MfaStatus>('/member/mfa');
export const setupMfaApi = () => authPost<MfaSetup>('mfa/setup', {});
/** 用一次动态码确认绑定并开启二次验证。 */
export const enableMfaApi = (code: string) => authPost<MfaRecoveryCodes>('mfa/enable', { code });
/** 用动态码或恢复码关闭二次验证；成功后服务端让本人所有会话失效。 */
export const disableMfaApi = (code: string) => authPost<unknown>('mfa/disable', { code });
/** 用动态码确认后重新生成恢复码，旧的全部作废。 */
export const regenerateRecoveryCodesApi = (code: string) =>
  authPost<MfaRecoveryCodes>('mfa/recovery-codes', { code });
export const getQRStatusApi = (id: string, proof: string) =>
  request<QRState>(`/member/qr/status?id=${encodeURIComponent(id)}`, {
    headers: { 'X-Member-QR-Proof': proof },
  });

export function encodeProof(bytes: Uint8Array) {
  return btoa(String.fromCodePoint(...bytes))
    .replaceAll('+', '-')
    .replaceAll('/', '_')
    .replace(/=+$/, '');
}
export function newProof() {
  return encodeProof(crypto.getRandomValues(new Uint8Array(32)));
}
export async function challengeFor(proof: string) {
  return encodeProof(
    new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(proof))),
  );
}

export function sceneFor(provider: AuthProvider, ua: string): string | undefined {
  const name = provider.provider;
  const inAlipay = /AlipayClient/i.test(ua);
  const inDouyin = /aweme|douyin/i.test(ua);
  const inQQ = /\bQQ\//i.test(ua);
  const inWechat = /MicroMessenger/i.test(ua);
  if (
    (name === 'wechat_mp' && inWechat) ||
    (name === 'douyin' && inDouyin) ||
    (name === 'alipay' && inAlipay)
  )
    return provider.scenes.includes('in_app') ? 'in_app' : undefined;
  if ((name === 'qq' && inQQ) || (name === 'wechat_open' && inWechat) || name === 'wechat_mp')
    return undefined;
  if (provider.scenes.includes('provider_qr')) return 'provider_qr';
  if (provider.scenes.includes('web')) return 'web';
  return undefined;
}
const pendingKey = 'vogoMemberPendingAuth';
export function storePending(pending: PendingAuth) {
  sessionStorage.setItem(pendingKey, JSON.stringify(pending));
}
export function readPending(): PendingAuth | undefined {
  try {
    const p = JSON.parse(sessionStorage.getItem(pendingKey) || 'null') as null | PendingAuth;
    return p &&
      Date.now() - p.createdAt < 300_000 &&
      p.createdAt <= Date.now() &&
      /^[\w-]{43}$/.test(p.verifier)
      ? p
      : undefined;
  } catch {
    return undefined;
  }
}
export function clearPending() {
  sessionStorage.removeItem(pendingKey);
}
