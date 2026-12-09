import type { Dayjs } from 'dayjs';

import { setCurrentTimezone } from '@vben/utils';

import config from 'ant-design-vue/es/vc-picker/generate/dayjs';
import dayjs from 'dayjs';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';

import { setupDatePickerTimezone } from '../date-picker-timezone';

const RFC3339 = 'YYYY-MM-DDTHH:mm:ssZ';
const SHOWN = 'YYYY-MM-DD HH:mm:ss';

const toDate = (value: string, format = RFC3339) => config.toDate(value, format) as Dayjs;
const shown = (date: Dayjs) => config.locale.format('en_US', date, SHOWN);

beforeAll(() => {
  setupDatePickerTimezone();
});

afterEach(() => {
  vi.useRealTimers();
  setCurrentTimezone();
});

describe('date picker time zone', () => {
  it('shows and sends picked times in the interface time zone', () => {
    // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
    setCurrentTimezone('Pacific/Kiritimati');
    const value = toDate('2026-12-09T03:30:47Z');

    expect(shown(value)).toBe('2026-12-09 17:30:47');
    expect(config.getHour(value)).toBe(17);
    expect(config.toString(config.setDate(value, 20), RFC3339)).toBe('2026-12-20T17:30:47+14:00');
    expect(config.toString(config.setHour(value, 8), RFC3339)).toBe('2026-12-09T08:30:47+14:00');
  });

  it('takes now and typed text in the interface time zone', () => {
    setCurrentTimezone('Pacific/Kiritimati');
    vi.useFakeTimers({ toFake: ['Date'] });
    // 此刻在 Kiritimati（UTC+14）已是 9 月 8 日，在 UTC 和东八区仍是 9 月 7 日。
    vi.setSystemTime(new Date('2026-09-07T10:15:30Z'));

    expect(shown(config.getNow())).toBe('2026-09-08 00:15:30');
    const typed = config.locale.parse('en_US', '2026-12-09 10:00:00', [SHOWN])!;
    expect(config.toString(typed, RFC3339)).toBe('2026-12-09T10:00:00+14:00');
  });

  it('keeps the text of values that carry no offset', () => {
    setCurrentTimezone('Pacific/Kiritimati');
    const day = toDate('2026-12-09', 'YYYY-MM-DD');

    expect(config.getDate(day)).toBe(9);
    expect(config.toString(config.addDate(day, 1), 'YYYY-MM-DD')).toBe('2026-12-10');
    expect(config.toString(toDate('10:00:00', 'HH:mm:ss'), 'HH:mm:ss')).toBe('10:00:00');
    expect(
      config.toString(config.toDate(['2026-12-01', '2026-12-31'], 'YYYY-MM-DD'), 'YYYY-MM-DD'),
    ).toEqual(['2026-12-01', '2026-12-31']);
    expect(config.toDate('', 'YYYY-MM-DD')).toBeNull();
  });

  it('shows dates handed in by pages at the same instant', () => {
    setCurrentTimezone('Pacific/Kiritimati');
    const fromPage = dayjs('2026-12-09T03:30:47Z');

    expect(shown(fromPage)).toBe('2026-12-09 17:30:47');
    expect(config.toString(fromPage, RFC3339)).toBe('2026-12-09T17:30:47+14:00');
  });

  it('uses the daylight saving offset of the picked date', () => {
    setCurrentTimezone('America/New_York');
    const summer = toDate('2026-10-20T10:00:00-04:00');

    expect(config.toString(config.addMonth(summer, 1), RFC3339)).toBe('2026-11-20T10:00:00-05:00');
    expect(config.toString(config.setMonth(summer, 11), RFC3339)).toBe('2026-12-20T10:00:00-05:00');
  });

  it('follows the interface time zone when it changes', () => {
    setCurrentTimezone('Pacific/Kiritimati');
    const value = toDate('2026-12-09T03:30:47Z');
    expect(shown(value)).toBe('2026-12-09 17:30:47');

    setCurrentTimezone('UTC');

    expect(shown(value)).toBe('2026-12-09 03:30:47');
    expect(config.toString(config.setHour(value, 5), RFC3339)).toBe('2026-12-09T05:30:47+00:00');
  });
});
