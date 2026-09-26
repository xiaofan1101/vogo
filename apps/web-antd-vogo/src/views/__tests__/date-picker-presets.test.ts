import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import dayjs from 'dayjs';
import { describe, expect, it } from 'vitest';

import {
  createDatePickerPresets,
  createFutureDateRangePresets,
  createHistoryDateRangePresets,
} from '#/utils/date-picker-presets';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo/src');
const translate = (key: string) => key;
const now = dayjs('2026-09-05 10:15:30');

function readSource(relativePath: string) {
  return readFileSync(join(appRoot, relativePath), 'utf8');
}

describe('date picker presets', () => {
  it('provides common single-date shortcuts', () => {
    const presets = createDatePickerPresets(now, translate);

    expect(presets.map(({ label }) => label)).toEqual([
      'core.datePicker.yesterday',
      'core.datePicker.today',
      'core.datePicker.tomorrow',
      'core.datePicker.after7Days',
      'core.datePicker.after1Month',
      'core.datePicker.after3Months',
      'core.datePicker.after6Months',
      'core.datePicker.after1Year',
    ]);
    expect(presets.map(({ value }) => value.format('YYYY-MM-DD HH:mm:ss'))).toEqual([
      '2026-09-04 10:15:30',
      '2026-09-05 10:15:30',
      '2026-09-06 10:15:30',
      '2026-09-12 10:15:30',
      '2026-10-05 10:15:30',
      '2026-12-05 10:15:30',
      '2027-03-05 10:15:30',
      '2027-09-05 10:15:30',
    ]);
  });

  it('provides the eight historical shortcuts with both clocks at midnight', () => {
    const presets = createHistoryDateRangePresets(now, translate);
    expect(presets.map(({ label }) => label)).toEqual([
      'core.datePicker.today',
      'core.datePicker.yesterday',
      'core.datePicker.last7Days',
      'core.datePicker.last30Days',
      'core.datePicker.last90Days',
      'core.datePicker.thisWeek',
      'core.datePicker.thisMonth',
      'core.datePicker.lastMonth',
    ]);
    expect(
      presets.map(({ value }) => value.map((date) => date.format('YYYY-MM-DD HH:mm:ss'))),
    ).toEqual([
      ['2026-09-05 00:00:00', '2026-09-05 00:00:00'],
      ['2026-09-04 00:00:00', '2026-09-04 00:00:00'],
      ['2026-08-30 00:00:00', '2026-09-05 00:00:00'],
      ['2026-08-07 00:00:00', '2026-09-05 00:00:00'],
      ['2026-06-08 00:00:00', '2026-09-05 00:00:00'],
      ['2026-08-31 00:00:00', '2026-09-05 00:00:00'],
      ['2026-09-01 00:00:00', '2026-09-05 00:00:00'],
      ['2026-08-01 00:00:00', '2026-08-31 00:00:00'],
    ]);
  });

  it('starts weeks on Monday and handles Sundays, year changes and leap months', () => {
    for (const [anchor, weekStart, monthStart, lastMonthStart, lastMonthEnd] of [
      ['2026-09-06', '2026-08-31', '2026-09-01', '2026-08-01', '2026-08-31'],
      ['2026-09-07', '2026-09-07', '2026-09-01', '2026-08-01', '2026-08-31'],
      ['2026-01-01', '2025-12-29', '2026-01-01', '2025-12-01', '2025-12-31'],
      ['2024-03-01', '2024-02-26', '2024-03-01', '2024-02-01', '2024-02-29'],
    ]) {
      const ranges = createHistoryDateRangePresets(dayjs(anchor), translate);
      expect(ranges[5]?.value[0].format('YYYY-MM-DD')).toBe(weekStart);
      expect(ranges[6]?.value[0].format('YYYY-MM-DD')).toBe(monthStart);
      expect(ranges[7]?.value.map((value) => value.format('YYYY-MM-DD'))).toEqual([
        lastMonthStart,
        lastMonthEnd,
      ]);
      expect(ranges.every(({ value }) => !value[1].isAfter(dayjs(anchor).endOf('day')))).toBe(true);
    }
  });

  it('provides future validity ranges from now', () => {
    const presets = createFutureDateRangePresets(now, translate);

    expect(presets.map(({ label }) => label)).toEqual([
      'core.datePicker.next7Days',
      'core.datePicker.next1Month',
      'core.datePicker.next3Months',
      'core.datePicker.next6Months',
      'core.datePicker.next1Year',
    ]);
    expect(presets.map(({ value }) => value[1].format('YYYY-MM-DD HH:mm:ss'))).toEqual([
      '2026-09-12 10:15:30',
      '2026-10-05 10:15:30',
      '2026-12-05 10:15:30',
      '2027-03-05 10:15:30',
      '2027-09-05 10:15:30',
    ]);
  });

  it('connects every application date picker to the matching shared presets', () => {
    const expectedPresetBindings: Record<string, [string, number]> = {
      'views/api-management/index.vue': ['datePickerPresets', 1],
      'views/member/list/components/member-editor.vue': ['datePickerPresets', 1],
      'views/monitor/alert-rule/index.vue': ['datePickerPresets', 1],
      'views/system/role/edit.vue': ['futureDateRangePresets', 1],
      'views/system/user/edit.vue': ['futureDateRangePresets', 1],
      'views/system/user/index.vue': ['datePickerPresets', 1],
      'views/tenant/list/edit.vue': ['datePickerPresets', 1],
    };

    for (const path of [
      'components/list-more-filters.vue',
      'views/member/checkin/index.vue',
      'views/system/login-log/index.vue',
      'views/system/oper-log/index.vue',
      'views/task-center/executions/index.vue',
      'views/tenant/audit/index.vue',
    ]) {
      expect(readSource(path), path).toContain('<HistoryRangePicker');
      expect(readSource(path), path).not.toContain('createDatePickerPresets');
    }

    for (const [path, [binding, expectedCount]] of Object.entries(expectedPresetBindings)) {
      const matches = readSource(path).match(new RegExp(`:presets=["']${binding}["']`, 'g')) ?? [];
      expect(matches.length, path).toBe(expectedCount);
    }
  });
});
