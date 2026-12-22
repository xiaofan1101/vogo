import { setCurrentTimezone } from '@vben/utils';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { timeText } from '../helpers';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

afterEach(() => {
  setCurrentTimezone();
});

describe('flow center time text', () => {
  it('shows times in the interface time zone like the other pages', () => {
    // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
    setCurrentTimezone('Pacific/Kiritimati');

    expect(timeText('2026-12-09T03:30:47Z')).toBe('2026-12-09 17:30:47');
    expect(timeText('')).toBe('—');
  });
});
