import dayjs from 'dayjs';
import { describe, expect, it } from 'vitest';

import { ATTACHMENT_DRIVERS, uploadedRangeParams } from '../system/attachment/attachment-filters';

describe('attachment filters', () => {
  it('offers every storage driver the platform supports', () => {
    expect(ATTACHMENT_DRIVERS).toEqual(['local', 's3', 'minio', 'oss', 'cos', 'us3']);
  });

  it('includes the whole last day of the upload range', () => {
    const params = uploadedRangeParams([
      dayjs('2026-10-01T15:00:00'),
      dayjs('2026-10-03T09:00:00'),
    ]);
    expect(dayjs(params.createdFrom).format('YYYY-MM-DD HH:mm:ss')).toBe('2026-10-01 00:00:00');
    expect(dayjs(params.createdTo).format('YYYY-MM-DD HH:mm:ss')).toBe('2026-10-04 00:00:00');
    expect(params.createdTo).toMatch(/[+-]\d{2}:\d{2}$|Z$/);
    expect(uploadedRangeParams(undefined)).toEqual({});
  });
});
