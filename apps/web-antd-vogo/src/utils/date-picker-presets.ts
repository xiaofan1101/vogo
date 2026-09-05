import type { Dayjs } from 'dayjs';

import dayjs from 'dayjs';

import { $t } from '#/locales';

type Translate = (key: string) => string;

interface DatePickerPreset<T> {
  label: string;
  value: T;
}

type DateRange = [Dayjs, Dayjs];

function label(translate: Translate, key: string) {
  return translate(`core.datePicker.${key}`);
}

export function createDatePickerPresets(
  anchor: Dayjs = dayjs(),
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
  anchor: Dayjs = dayjs(),
  translate: Translate = $t,
): DatePickerPreset<DateRange>[] {
  const endOfToday = anchor.endOf('day');
  const yesterday = anchor.subtract(1, 'day');
  const lastMonth = anchor.subtract(1, 'month');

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
      label: label(translate, 'last3Months'),
      value: [anchor.subtract(3, 'month').startOf('day'), endOfToday],
    },
    {
      label: label(translate, 'last6Months'),
      value: [anchor.subtract(6, 'month').startOf('day'), endOfToday],
    },
    {
      label: label(translate, 'last1Year'),
      value: [anchor.subtract(1, 'year').startOf('day'), endOfToday],
    },
    {
      label: label(translate, 'thisMonth'),
      value: [anchor.startOf('month'), anchor.endOf('month')],
    },
    {
      label: label(translate, 'lastMonth'),
      value: [lastMonth.startOf('month'), lastMonth.endOf('month')],
    },
    {
      label: label(translate, 'thisYear'),
      value: [anchor.startOf('year'), anchor.endOf('year')],
    },
  ];
}

export function createFutureDateRangePresets(
  anchor: Dayjs = dayjs(),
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
