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
export interface AuthResult {
  status: string;
  accessToken?: string;
  /** 这次登录恢复了本人注销的账号。 */
  restored?: boolean;
  grant?: string;
  flowId?: string;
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
export const getQRStatusApi = (id: string, proof: string) =>
  request<QRState>(`/member/qr/status?id=${encodeURIComponent(id)}`, {
    headers: { 'X-Member-QR-Proof': proof },
  });

export function encodeProof(bytes: Uint8Array) {
  return btoa(String.fromCharCode(...bytes))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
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
