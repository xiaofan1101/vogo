import { describe, expect, it } from 'vitest';

import { nextAvatarRefreshDelay } from '../avatar-refresh';

describe('avatar address refresh', () => {
  const now = 1_000_000_000_000;

  it('refreshes one minute before the signed address expires', () => {
    expect(nextAvatarRefreshDelay(now / 1000 + 300, now)).toBe(240_000);
  });

  it('waits at least thirty seconds even when the address is about to expire', () => {
    expect(nextAvatarRefreshDelay(now / 1000 + 10, now)).toBe(30_000);
  });

  it('does nothing without an avatar', () => {
    expect(nextAvatarRefreshDelay(undefined, now)).toBeNull();
    expect(nextAvatarRefreshDelay(0, now)).toBeNull();
  });
});
