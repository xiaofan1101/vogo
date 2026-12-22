import dayjs from 'dayjs';
import timezone from 'dayjs/plugin/timezone';
import utc from 'dayjs/plugin/utc';
import { describe, expect, it } from 'vitest';

import { usageRange } from '../app-usage';

dayjs.extend(utc);
dayjs.extend(timezone);

describe('usage range', () => {
  // 用量按 UTC 日期统计：上海时间 1 月 2 日早上 7 点在 UTC 还是 1 月 1 日。
  it('counts days by the UTC date instead of the interface date', () => {
    const now = dayjs.tz('2027-01-02 07:00:00', 'Asia/Shanghai');
    expect(usageRange(now, 7)).toEqual({ from: '2026-12-26', to: '2027-01-01' });
  });

  it('includes today when one day is asked for', () => {
    const now = dayjs.tz('2026-12-22 12:00:00', 'UTC');
    expect(usageRange(now, 1)).toEqual({ from: '2026-12-22', to: '2026-12-22' });
  });
});
