import type { UserApi } from '#/api/system/user';

import { $t } from '#/locales';

export interface UserOperationTarget {
  id: string;
  isLastPlatformSuperAdmin?: boolean;
  isPlatformSuperAdmin?: boolean;
}

export interface UserOperationContext {
  currentIsPlatformSuperAdmin: boolean;
  currentUserId?: string;
}

/**
 * 不能删除、停用或批量操作的账号：当前登录账号、最后一个平台超级管理员，
 * 以及非平台超级管理员面对的平台超级管理员。与后端校验一致。
 */
export function isUserOperationLocked(
  record: UserOperationTarget,
  context: UserOperationContext,
): boolean {
  return (
    record.id === context.currentUserId ||
    Boolean(record.isLastPlatformSuperAdmin) ||
    (Boolean(record.isPlatformSuperAdmin) && !context.currentIsPlatformSuperAdmin)
  );
}

/** 不能手动锁定、解锁或重置二次验证的账号：当前登录账号，以及非平台超级管理员面对的平台超级管理员。 */
export function isManualLockDisabled(
  record: UserOperationTarget,
  context: UserOperationContext,
): boolean {
  return (
    record.id === context.currentUserId ||
    Boolean(record.isPlatformSuperAdmin && !context.currentIsPlatformSuperAdmin)
  );
}

/** 不能改密、强制改密时的原因：本人、身份源托管的密码、受保护的平台超级管理员；能操作时为空。 */
export function passwordBlockedReason(
  record: UserApi.Item,
  context: UserOperationContext,
  reset = false,
): string {
  if (record.id === context.currentUserId) {
    return reset
      ? $t('system.user.passwordChange.selfReset')
      : $t('system.user.passwordChange.self');
  }
  if (record.identitySourceId && record.identitySourceId !== '0')
    return $t('identity.managedPassword');
  if (record.isPlatformSuperAdmin && !context.currentIsPlatformSuperAdmin)
    return $t('system.user.passwordChange.protected');
  return '';
}
