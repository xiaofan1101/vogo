import { describe, expect, it } from 'vitest';

import { buildCronExpression, DEFAULT_CRON_RULE } from '../system/cron/cron-builder';

describe('cron expression builder', () => {
  it('builds six-field expressions with a seconds column', () => {
    expect(buildCronExpression({ ...DEFAULT_CRON_RULE, kind: 'everyMinutes', minutes: 15 })).toBe(
      '0 */15 * * * *',
    );
    expect(buildCronExpression({ ...DEFAULT_CRON_RULE, kind: 'hourly', minute: 5 })).toBe(
      '0 5 * * * *',
    );
    expect(buildCronExpression({ ...DEFAULT_CRON_RULE, hour: 2, kind: 'daily', minute: 30 })).toBe(
      '0 30 2 * * *',
    );
    expect(
      buildCronExpression({ ...DEFAULT_CRON_RULE, hour: 9, kind: 'weekly', minute: 0, weekday: 1 }),
    ).toBe('0 0 9 * * 1');
    expect(
      buildCronExpression({ ...DEFAULT_CRON_RULE, day: 1, hour: 3, kind: 'monthly', minute: 0 }),
    ).toBe('0 0 3 1 * *');
  });
});
