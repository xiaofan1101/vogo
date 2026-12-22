import type { Dayjs } from 'dayjs';

import { $t } from '#/locales';
import { interfaceNow } from '#/utils/interface-time';

type Translate = (key: string) => string;

interface DatePickerPreset<T> {
  label: string;
  value: T;
}

type DateRange = [Dayjs, Dayjs];

function label(translate: Translate, key: string) {
  return translate(`core.datePicker.${key}`);
}

// 默认从界面时区的现在算起：「今天」「当天零点」按界面时区，不按浏览器时区。
export function createDatePickerPresets(
  anchor: Dayjs = interfaceNow(),
  translate: Translate = $t,
): DatePickerPreset<Dayjs>[] {
  return [
    { label: label(translate, 'yesterday'), value: anchor.subtract(1, 'day') },
    { label: label(translate, 'today'), value: anchor },
    { label: label(translate, 'tomorrow'), value: anchor.add(1, 'day') },
    { label: label(translate, 'after7Days'), value: anchor.add(7, 'day') },
    { label: label(translate, 'after1Month'), value: anchor.add(1, 'month') },
    { label: label(translate, 'after3Months'), value: anchor.add(3, 'month') },
    { label: label(translate, 'after6Months'), value: anchor.add(6, 'month') },
    { label: label(translate, 'after1Year'), value: anchor.add(1, 'year') },
  ];
}

export function createHistoryDateRangePresets(
  anchor: Dayjs = interfaceNow(),
  translate: Translate = $t,
): DatePickerPreset<DateRange>[] {
  // Each shortcut covers whole days: from the first day's midnight to the last day's final second.
  const endOfToday = anchor.endOf('day');
  const yesterday = anchor.subtract(1, 'day');
  const lastMonth = anchor.subtract(1, 'month');
  // History searches use Monday as the first day of the week in every locale.
  const startOfWeek = anchor.subtract((anchor.day() + 6) % 7, 'day').startOf('day');

  return [
    {
      label: label(translate, 'today'),
      value: [anchor.startOf('day'), endOfToday],
    },
    {
      label: label(translate, 'yesterday'),
      value: [yesterday.startOf('day'), yesterday.endOf('day')],
    },
    {
      label: label(translate, 'last7Days'),
      value: [anchor.subtract(6, 'day').startOf('day'), endOfToday],
    },
    {
      label: label(translate, 'last30Days'),
      value: [anchor.subtract(29, 'day').startOf('day'), endOfToday],
    },
    {
      label: label(translate, 'last90Days'),
      value: [anchor.subtract(89, 'day').startOf('day'), endOfToday],
    },
    {
      label: label(translate, 'thisWeek'),
      value: [startOfWeek, endOfToday],
    },
    {
      label: label(translate, 'thisMonth'),
      value: [anchor.startOf('month'), endOfToday],
    },
    {
      label: label(translate, 'lastMonth'),
      value: [lastMonth.startOf('month'), lastMonth.endOf('month')],
    },
  ];
}

export function createFutureDateRangePresets(
  anchor: Dayjs = interfaceNow(),
  translate: Translate = $t,
): DatePickerPreset<DateRange>[] {
  return [
    { label: label(translate, 'next7Days'), value: [anchor, anchor.add(7, 'day')] },
    { label: label(translate, 'next1Month'), value: [anchor, anchor.add(1, 'month')] },
    { label: label(translate, 'next3Months'), value: [anchor, anchor.add(3, 'month')] },
    { label: label(translate, 'next6Months'), value: [anchor, anchor.add(6, 'month')] },
    { label: label(translate, 'next1Year'), value: [anchor, anchor.add(1, 'year')] },
  ];
}
