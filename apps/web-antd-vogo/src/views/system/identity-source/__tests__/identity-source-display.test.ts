import { describe, expect, it } from 'vitest';

import { IDENTITY_ACCOUNT_STATUSES, runCount } from '../identity-display';

describe('identity source display', () => {
  it('distinguishes missing results from zero counts for each sync metric', () => {
    const summary = { departments: 3, revoked: 1, users: 12 };
    expect(runCount(summary, 'users')).toBe(12);
    expect(runCount(summary, 'departments')).toBe(3);
    expect(runCount(summary, 'revoked')).toBe(1);
    expect(runCount({ users: 0 }, 'departments')).toBe(0);
    expect(runCount(undefined, 'users')).toBe('—');
    expect(runCount({ queueDelayMs: 20 }, 'revoked')).toBe('—');
  });

  it('filters accounts by every directory identity status', () => {
    expect(IDENTITY_ACCOUNT_STATUSES).toEqual([
      'active',
      'disabled',
      'revoked',
      'missing',
      'conflict',
    ]);
  });
});
