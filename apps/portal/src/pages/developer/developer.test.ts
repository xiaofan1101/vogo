import { describe, expect, it } from 'vitest';

import { expiryDateRange, expiryFromDate, parseAllowlist, usageRange } from './developer';

describe('developer center helpers', () => {
  // 到期日最早明天、最晚为最长有效天数之后，按浏览器本地日期给日期框做上下限。
  it('limits the token expiry date from tomorrow to the maximum lifetime', () => {
    const now = new Date(2026, 11, 22, 10, 0, 0);
    expect(expiryDateRange(now, 3650)).toEqual({ max: '2036-12-19', min: '2026-12-23' });
  });

  it('expires at the end of the chosen local day', () => {
    const now = new Date(2026, 11, 22, 10, 0, 0);
    expect(expiryFromDate('2027-01-31', now, 3650)).toBe(
      new Date(2027, 0, 31, 23, 59, 59).toISOString(),
    );
  });

  // 日期框里能选的最晚一天，服务器必须接受：它按「现在起 maxDays 天」算上限，当天结束会超出。
  it.each([1, 30, 3650])('keeps the last selectable day within %i days', (maxDays) => {
    const now = new Date(2026, 11, 22, 10, 0, 0);
    const { max } = expiryDateRange(now, maxDays);
    const expiry = new Date(expiryFromDate(max, now, maxDays)).getTime();
    const limit = now.getTime() + maxDays * 24 * 60 * 60 * 1000;
    expect(expiry).toBeLessThan(limit);
    expect(expiry).toBeGreaterThan(limit - 60 * 60 * 1000);
  });

  // 用量按 UTC 日期统计，含今天。
  it('asks for usage by UTC dates including today', () => {
    expect(usageRange(new Date('2027-01-02T01:00:00Z'), 30)).toEqual({
      from: '2026-12-04',
      to: '2027-01-02',
    });
  });

  it('drops blank lines and spaces from the IP allowlist', () => {
    expect(parseAllowlist(' 203.0.113.10 \n\n10.0.0.0/24\n')).toEqual([
      '203.0.113.10',
      '10.0.0.0/24',
    ]);
  });
});
