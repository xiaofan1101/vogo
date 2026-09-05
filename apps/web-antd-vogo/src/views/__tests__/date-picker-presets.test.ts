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

  it('provides common history ranges with complete calendar-day boundaries', () => {
    const presets = createHistoryDateRangePresets(now, translate);

    expect(presets.map(({ label }) => label)).toEqual([
      'core.datePicker.today',
      'core.datePicker.yesterday',
      'core.datePicker.last7Days',
      'core.datePicker.last30Days',
      'core.datePicker.last3Months',
      'core.datePicker.last6Months',
      'core.datePicker.last1Year',
      'core.datePicker.thisMonth',
      'core.datePicker.lastMonth',
      'core.datePicker.thisYear',
    ]);
    expect(presets[2]?.value.map((value) => value.format('YYYY-MM-DD HH:mm:ss'))).toEqual([
      '2026-08-30 00:00:00',
      '2026-09-05 23:59:59',
    ]);
    expect(presets[6]?.value.map((value) => value.format('YYYY-MM-DD HH:mm:ss'))).toEqual([
      '2025-09-05 00:00:00',
      '2026-09-05 23:59:59',
    ]);
    expect(presets[8]?.value.map((value) => value.format('YYYY-MM-DD HH:mm:ss'))).toEqual([
      '2026-08-01 00:00:00',
      '2026-08-31 23:59:59',
    ]);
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
      'views/config-center/access/index.vue': ['datePickerPresets', 1],
      'views/member/checkin/index.vue': ['datePickerPresets', 2],
      'views/member/list/index.vue': ['datePickerPresets', 1],
      'views/monitor/alert-rule/index.vue': ['datePickerPresets', 1],
      'views/system/login-log/index.vue': ['historyDateRangePresets', 1],
      'views/system/oper-log/index.vue': ['historyDateRangePresets', 1],
      'views/system/role/edit.vue': ['futureDateRangePresets', 1],
      'views/system/user/edit.vue': ['futureDateRangePresets', 1],
      'views/system/user/index.vue': ['datePickerPresets', 1],
      'views/task-center/executions/index.vue': ['historyDateRangePresets', 1],
      'views/tenant/audit/index.vue': ['historyDateRangePresets', 1],
      'views/tenant/list/edit.vue': ['datePickerPresets', 1],
    };

    for (const [path, [binding, expectedCount]] of Object.entries(expectedPresetBindings)) {
      const matches = readSource(path).match(new RegExp(`:presets=["']${binding}["']`, 'g')) ?? [];
      expect(matches.length, path).toBe(expectedCount);
    }
  });
});
