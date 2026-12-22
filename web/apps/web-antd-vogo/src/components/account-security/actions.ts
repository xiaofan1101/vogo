import { $t } from '#/locales';

export interface SecurityTarget {
  id: string;
  /** 来自登录日志时，username 只代表登录当时的快照。 */
  fromLoginLog?: boolean;
  username: string;
}
/**
 * 会削弱账号保护的操作，提交前要输入操作人自己的验证器动态码复核，与后端 stepUpActions 和两端的重置二次验证接口一致。
 * 锁定、解锁、下线、有效期、改密要求、开启二次验证要求和各类发送不复核，与用户管理、在线用户等原有入口一致。
 */
export const stepUpActions = ['reset-mfa', 'rebind', 'renew-codes', 'cancel-mfa'];
export const batchActions = [
  'require',
  'cancel',
  'lock',
  'unlock',
  'validity',
  'require-mfa',
  'cancel-mfa',
  'kick',
  'invite',
];
export function securityLabel(action: string): string {
  const existing: Record<string, string> = {
    require: 'system.user.passwordChange.require',
    cancel: 'system.user.passwordChange.cancel',
    'reset-mfa': 'system.texts.resetMfa',
    lock: 'system.texts.lock',
    unlock: 'system.texts.unlock',
    'reset-password': 'system.texts.resetPassword',
  };
  return $t(existing[action] ?? `security.${action}`);
}
export function securityPermissions(member: boolean, action: string): string[] {
  const p = member ? 'member:tenant-member' : 'system:user';
  const reset = member ? 'reset-mfa' : 'resetMfa';
  switch (action) {
    case 'cancel':
    case 'require': {
      return [p + (member ? ':force-password-change' : ':forcePasswordChange')];
    }
    case 'cancel-mfa':
    case 'require-mfa': {
      return [`${p}:policy`];
    }
    case 'clear-failures': {
      return [`${p}:unlock`];
    }
    case 'device':
    case 'lock':
    case 'unlock': {
      return [`${p}:${action}`];
    }
    case 'kick': {
      return [member ? `${p}:kick` : 'security:online:kick'];
    }
    case 'rebind': {
      return [`${p}:${reset}`, `${p}:policy`];
    }
    case 'renew-codes':
    case 'reset-mfa': {
      return [`${p}:${reset}`];
    }
    case 'validity': {
      return member ? [`${p}:policy`] : [`${p}:policy`, `${p}:edit`];
    }
    default: {
      return [`${p}:delivery`];
    }
  }
}
