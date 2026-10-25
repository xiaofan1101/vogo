import { describe, expect, it } from 'vitest';

import { isUserOperationLocked } from '../system/user/user-operations';

const base = { id: '7', isLastPlatformSuperAdmin: false, isPlatformSuperAdmin: false };

describe('user operations that would lock administrators out', () => {
  it('locks the signed-in account and protected super administrators', () => {
    const context = { currentIsPlatformSuperAdmin: false, currentUserId: '7' };
    expect(isUserOperationLocked(base, context)).toBe(true);
    expect(isUserOperationLocked({ ...base, id: '8' }, context)).toBe(false);
    expect(isUserOperationLocked({ ...base, id: '8', isPlatformSuperAdmin: true }, context)).toBe(
      true,
    );
    expect(
      isUserOperationLocked(
        { ...base, id: '8', isLastPlatformSuperAdmin: true, isPlatformSuperAdmin: true },
        { ...context, currentIsPlatformSuperAdmin: true },
      ),
    ).toBe(true);
  });
});
