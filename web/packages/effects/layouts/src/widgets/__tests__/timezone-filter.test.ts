import { describe, expect, it } from 'vitest';

import { filterTimezoneOptions } from '../timezone/filter';

const options = [
  { label: '(UTC-05:00) America/New_York', value: 'America/New_York' },
  { label: '(UTC+08:00) Asia/Shanghai', value: 'Asia/Shanghai' },
  { label: '(UTC+09:00) Asia/Tokyo', value: 'Asia/Tokyo' },
];

describe('timezone dialog search', () => {
  it('keeps every option when the keyword is blank', () => {
    expect(filterTimezoneOptions(options, '')).toEqual(options);
    expect(filterTimezoneOptions(options, '   ')).toEqual(options);
  });

  it('matches the timezone name or the offset without case sensitivity', () => {
    expect(
      filterTimezoneOptions(options, 'shanghai').map((item) => item.value),
    ).toEqual(['Asia/Shanghai']);
    expect(
      filterTimezoneOptions(options, ' ASIA ').map((item) => item.value),
    ).toEqual(['Asia/Shanghai', 'Asia/Tokyo']);
    expect(
      filterTimezoneOptions(options, '+09').map((item) => item.value),
    ).toEqual(['Asia/Tokyo']);
  });

  it('matches the value when the label does not contain it', () => {
    const labelled = [{ label: 'New York', value: 'America/New_York' }];
    expect(filterTimezoneOptions(labelled, 'america')).toEqual(labelled);
  });

  it('returns nothing when no timezone matches', () => {
    expect(filterTimezoneOptions(options, 'mars')).toEqual([]);
  });
});
