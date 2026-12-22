import { describe, expect, it } from 'vitest';

import {
  isSupportedTimezone,
  matchesTimezone,
  timezoneOptions,
  withTimezone,
} from '#/utils/timezone-options';

// 固定时刻，避免夏令时让偏移随测试日期变化。
const WINTER = new Date('2026-01-15T00:00:00Z');
const SUMMER = new Date('2026-07-15T00:00:00Z');

function labelOf(value: string, at = WINTER) {
  return timezoneOptions(at).find((option) => option.value === value)?.label;
}

describe('system timezone options', () => {
  it('labels every timezone with its UTC offset and sorts by offset', () => {
    const options = timezoneOptions(WINTER);
    const indexOf = (value: string) => options.findIndex((option) => option.value === value);

    expect(labelOf('Asia/Shanghai')).toBe('(UTC+08:00) Asia/Shanghai');
    expect(labelOf('America/New_York')).toBe('(UTC-05:00) America/New_York');
    expect(labelOf('UTC')).toBe('(UTC+00:00) UTC');
    expect(indexOf('America/New_York')).toBeLessThan(indexOf('UTC'));
    expect(indexOf('UTC')).toBeLessThan(indexOf('Asia/Shanghai'));
  });

  it('uses the offset in effect at the given time', () => {
    expect(labelOf('America/New_York', SUMMER)).toBe('(UTC-04:00) America/New_York');
  });

  it('keeps a saved timezone that is not in the list', () => {
    const options = timezoneOptions(WINTER);

    expect(withTimezone(options, 'Asia/Shanghai', WINTER)).toBe(options);
    expect(withTimezone(options, 'PRC', WINTER).at(-1)).toEqual({
      label: '(UTC+08:00) PRC',
      value: 'PRC',
    });
  });

  it('matches search input against the name and the offset', () => {
    const shanghai = { label: '(UTC+08:00) Asia/Shanghai', value: 'Asia/Shanghai' };

    expect(matchesTimezone('shanghai', shanghai)).toBe(true);
    expect(matchesTimezone('+08', shanghai)).toBe(true);
    expect(matchesTimezone('tokyo', shanghai)).toBe(false);
    expect(matchesTimezone('tokyo')).toBe(false);
  });

  it('accepts only timezones the browser can compute', () => {
    expect(isSupportedTimezone('Asia/Shanghai')).toBe(true);
    expect(isSupportedTimezone('UTC')).toBe(true);
    expect(isSupportedTimezone('Mars/Olympus')).toBe(false);
    expect(isSupportedTimezone('')).toBe(false);
  });
});
