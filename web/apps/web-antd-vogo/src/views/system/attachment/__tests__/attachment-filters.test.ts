import { setCurrentTimezone } from '@vben/utils';

import dayjs from 'dayjs';
import { afterEach, describe, expect, it } from 'vitest';

import { ATTACHMENT_DRIVERS, uploadedRangeParams } from '../attachment-filters';

afterEach(() => {
  setCurrentTimezone();
});

describe('attachment filters', () => {
  it('offers every storage driver the platform supports', () => {
    expect(ATTACHMENT_DRIVERS).toEqual(['local', 's3', 'minio', 'oss', 'cos', 'us3']);
  });

  it('includes the whole last day of the upload range', () => {
    const params = uploadedRangeParams(['2026-10-01', '2026-10-03']);
    expect(dayjs(params.createdFrom).format('YYYY-MM-DD HH:mm:ss')).toBe('2026-10-01 00:00:00');
    expect(dayjs(params.createdTo).format('YYYY-MM-DD HH:mm:ss')).toBe('2026-10-04 00:00:00');
    expect(params.createdTo).toMatch(/[+-]\d{2}:\d{2}$|Z$/);
    expect(uploadedRangeParams(undefined)).toEqual({});
  });

  it('counts the picked days in the interface time zone', () => {
    // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
    setCurrentTimezone('Pacific/Kiritimati');

    expect(uploadedRangeParams(['2026-10-01', '2026-10-03'])).toEqual({
      createdFrom: '2026-10-01T00:00:00+14:00',
      createdTo: '2026-10-04T00:00:00+14:00',
    });
  });
});
