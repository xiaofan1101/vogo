import { describe, expect, it } from 'vitest';

import { formatLocalDate, formatLocalDateTime } from './time-text';

describe('time text', () => {
  it('shows UTC RFC 3339 times in the visitor time zone', () => {
    const value = '2026-12-01T23:30:05Z';

    // 换回浏览器时区的同一钟点，应当正好是后端给的时刻。
    const shown = formatLocalDateTime(value);
    expect(shown).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
    expect(new Date(shown.replace(' ', 'T')).toISOString()).toBe('2026-12-01T23:30:05.000Z');
    expect(formatLocalDate(value)).toBe(shown.slice(0, 10));
    expect(formatLocalDate(value)).toBe(new Date(value).toLocaleDateString('sv-SE'));
  });

  it('shows nothing when there is no usable time', () => {
    expect(formatLocalDate('')).toBe('');
    expect(formatLocalDate(undefined)).toBe('');
    expect(formatLocalDateTime('not a time')).toBe('');
  });
});
