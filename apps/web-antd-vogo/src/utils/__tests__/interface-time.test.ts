import { setCurrentTimezone } from '@vben/utils';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { interfaceNow, parseInterfaceTime } from '../interface-time';

afterEach(() => {
  vi.useRealTimers();
  setCurrentTimezone();
});

describe('interface time', () => {
  it('gives the current date and time in the interface time zone', () => {
    // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
    setCurrentTimezone('Pacific/Kiritimati');
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-09-07T10:15:30Z'));

    expect(interfaceNow().format()).toBe('2026-09-08T00:15:30+14:00');
    expect(interfaceNow().startOf('day').toISOString()).toBe('2026-09-07T10:00:00.000Z');
  });

  it('reads times without an offset as interface wall-clock times', () => {
    setCurrentTimezone('Pacific/Kiritimati');

    expect(parseInterfaceTime('2026-09-08 00:00:00').toISOString()).toBe(
      '2026-09-07T10:00:00.000Z',
    );
    expect(parseInterfaceTime('2026-09-08').format()).toBe('2026-09-08T00:00:00+14:00');
  });

  it('keeps the instant of times that carry an offset', () => {
    setCurrentTimezone('Pacific/Kiritimati');

    expect(parseInterfaceTime('2026-12-09T03:30:47Z').format('YYYY-MM-DD HH:mm:ss')).toBe(
      '2026-12-09 17:30:47',
    );
    expect(parseInterfaceTime('2026-12-09T11:30:47+08:00').toISOString()).toBe(
      '2026-12-09T03:30:47.000Z',
    );
  });

  it('uses the daylight saving offset of the date it reads', () => {
    setCurrentTimezone('America/New_York');

    expect(parseInterfaceTime('2026-07-01 09:00:00').format()).toBe('2026-07-01T09:00:00-04:00');
    expect(parseInterfaceTime('2026-12-01 09:00:00').format()).toBe('2026-12-01T09:00:00-05:00');
  });
});
