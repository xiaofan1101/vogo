import { describe, expect, it, vi } from 'vitest';

import {
  IDENTITY_ACCOUNT_STATUSES,
  runSummaryText,
} from '../system/identity-source/identity-display';

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${Object.values(params).join(',')}` : key,
}));

describe('identity source display', () => {
  it('summarizes what a sync run found', () => {
    expect(runSummaryText({ departments: 3, revoked: 1, users: 12 })).toBe(
      'identity.runSummary:12,3,1',
    );
    expect(runSummaryText(undefined)).toBe('—');
    expect(runSummaryText({ queueDelayMs: 20 })).toBe('—');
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
