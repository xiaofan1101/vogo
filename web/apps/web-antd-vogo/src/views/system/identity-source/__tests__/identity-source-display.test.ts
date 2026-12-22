import { ref } from 'vue';

import { describe, expect, it, vi } from 'vitest';

import { IDENTITY_ACCOUNT_STATUSES, runCount } from '../identity-display';
import { useIdentityColumns } from '../use-identity-columns';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

describe('identity source display', () => {
  // identityField 按参数生成列，账号列还随身份源类型变化，直接检查两种布局的结果。
  it.each([false, true])('checks generated columns for data-only mode %s', (dataOnly) => {
    const tables = useIdentityColumns(ref(dataOnly));
    for (const [name, columns] of Object.entries(tables)) {
      const keys = columns.value.map((column) => column.key);
      for (const column of columns.value) {
        expect(column.width, name).toBeGreaterThanOrEqual(50);
        expect(column.width, name).toBeLessThanOrEqual(360);
      }
      expect(
        keys.filter((key) => ['createdBy', 'deletedAt', 'deletedBy', 'updatedBy'].includes(key)),
      ).toEqual([]);
      const tail = name === 'runColumns' ? ['status', 'createdAt'] : ['status'];
      if (name !== 'accountColumns' || !dataOnly) tail.push('action');
      expect(keys.slice(-tail.length), name).toEqual(tail);
    }
  });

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
