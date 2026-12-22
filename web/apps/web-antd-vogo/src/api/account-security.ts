import { requestClient } from '#/api/request';

export interface SecuritySummary {
  username?: string;
  /** 账号当前能否登录：启用、在有效期内且未锁定 */
  active: boolean;
  local: boolean;
  mfaEnabled: boolean;
  mfaRequired: boolean;
  tenantMfaRequired: boolean;
  mfaSince: string;
  recoveryCount: number;
  changeRequested: boolean;
  mustChange: boolean;
  passwordExpired: boolean;
  passwordChangedAt: string;
  lockedUntil: string;
  validFrom: string;
  validUntil: string;
  mail: string;
  mailVerified: boolean;
  loginPhone: string;
  phoneVerified: boolean;
  canMail: boolean;
  canSms: boolean;
  canInvite: boolean;
  devices: { key: string; ip: string; agent: string; method: string; loginTime: string }[];
  bindings: { provider: string; status: string; boundAt: string }[];
  events: {
    action: string;
    createdAt: string;
    actor: string;
    destination: string;
    result: string;
  }[];
}
export interface SecurityCommand {
  ids: string[];
  action: string;
  operatorCode: string;
  device?: string;
  from?: null | string;
  until?: null | string;
}
function path(member: boolean) {
  return member ? '/admin/member/security' : '/admin/user/security';
}
export function getSecurityApi(member: boolean, id: string) {
  return requestClient.get<SecuritySummary>(path(member), { params: { id } });
}
export function manageSecurityApi(member: boolean, command: SecurityCommand): Promise<unknown> {
  return requestClient.post(path(member), command);
}
export function verifyContactApi(data: {
  channel: 'email' | 'sms';
  code: string;
  password: string;
}): Promise<unknown> {
  return requestClient.post('/admin/user/verify-contact', data);
}
