import { requestClient } from '#/api/request';

export interface MemberProviderConfig {
  primaryAppId: string;
  id: string;
  provider: string;
  name: string;
  mode: 'custom' | 'disabled' | 'platform';
  platformAppId: string;
  clientId: string;
  callbackUrl: string;
  eventUrl: string;
  teamId: string;
  keyId: string;
  subjectType: string;
  status: number;
  version: number;
  configured: boolean;
  allowRegistration: boolean;
  primary: boolean;
  migrationUntil: string;
  scenes: string[];
}
export interface MemberProviderSave extends Partial<MemberProviderConfig> {
  clientSecret?: string;
  privateKey?: string;
  publicKey?: string;
  migrationDays?: number;
}
export interface MemberSMSConfig {
  enabled: boolean;
  allowRegistration: boolean;
  templateId: string;
  version: number;
  allowedPrefixes: string[];
  hourLimit: number;
  dayLimit: number;
  tenantDayLimit: number;
  codeExpireMinutes: number;
  maxAttempts: number;
  resendIntervalSeconds: number;
}
export const getMemberProvidersApi = (platform = false) =>
  requestClient.get<{ items: MemberProviderConfig[] }>(
    platform ? '/admin/member/oauth/platform/apps' : '/admin/member/oauth/providers',
  );
export const saveMemberProviderApi = (data: MemberProviderSave, platform = false) =>
  requestClient.post<{ id: string }>(
    platform ? '/admin/member/oauth/platform/apps/save' : '/admin/member/oauth/providers/save',
    data,
  );
export const getMemberAvailableAppsApi = () =>
  requestClient.get<{ items: MemberProviderConfig[] }>('/admin/member/oauth/platform/available');
export const grantMemberAppApi = (data: { appId: string; enabled: boolean; tenantId: string }) =>
  requestClient.post('/admin/member/oauth/platform/grant', data);
export const getMemberSMSConfigApi = () =>
  requestClient.get<MemberSMSConfig>('/admin/member/sms-login/config');
export const saveMemberSMSConfigApi = (data: MemberSMSConfig) =>
  requestClient.post('/admin/member/sms-login/config/save', data);

export interface MemberAuthHealth {
  orphanCredentials: number;
  failedRevocations: { attempts: number; error: string; errorCode: string; id: string }[];
}
export const getMemberAuthHealthApi = () =>
  requestClient.get<MemberAuthHealth>('/admin/member/oauth/health');
export const retryMemberRevokeApi = (id: string) =>
  requestClient.post('/admin/member/oauth/revoke/retry', { id });
