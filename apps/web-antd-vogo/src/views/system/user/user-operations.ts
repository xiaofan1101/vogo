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
