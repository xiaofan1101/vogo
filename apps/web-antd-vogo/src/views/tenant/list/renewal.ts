import type { Dayjs } from 'dayjs';

import type { TenantApi } from '#/api/tenant/tenant';

import { $t } from '#/locales';
import { parseInterfaceTime } from '#/utils/interface-time';

/** 一次续费最多续到起算时刻多少年后，与后端 renewal.RenewMaxYears 一致。 */
export const RENEW_MAX_YEARS = 10;

export interface RenewShortcut {
  amount: number;
  unit: 'month' | 'year';
}

/** 续费弹窗的快捷时长：从起算时刻往后加。 */
export const RENEW_SHORTCUTS: RenewShortcut[] = [
  { amount: 1, unit: 'month' },
  { amount: 3, unit: 'month' },
  { amount: 6, unit: 'month' },
  { amount: 1, unit: 'year' },
  { amount: 2, unit: 'year' },
  { amount: 3, unit: 'year' },
];

export interface RenewSpan {
  days: number;
  months: number;
  years: number;
}

const DAY_FORMAT = 'YYYY-MM-DD';

/** 续费的起算时刻：还没到期的从原到期时间起算，已过期或长期有效的从现在起算（与后端一致）。 */
export function renewBase(currentExpireAt: string, now: Dayjs): Dayjs {
  if (!currentExpireAt) return now;
  const current = parseInterfaceTime(currentExpireAt);
  return current.isAfter(now) ? current : now;
}

/** 选中的到期日按界面时区取当天最后一秒（不带毫秒，与发给后端的值一致），这一天仍可使用。 */
export function renewDayEnd(day: string): Dayjs {
  return parseInterfaceTime(day).endOf('day').millisecond(0);
}

/** 发给后端的到期时间：带时区偏移的 RFC 3339。 */
export function renewExpireAt(day: string): string {
  return renewDayEnd(day).format('YYYY-MM-DDTHH:mm:ssZ');
}

/** 快捷时长对应的到期日。 */
export function shortcutDay(base: Dayjs, shortcut: RenewShortcut): string {
  return base.add(shortcut.amount, shortcut.unit).format(DAY_FORMAT);
}

/** 可选的到期日：当天最后一秒要晚于起算时刻，最晚到起算时刻 10 年后的那天。 */
export function isRenewDayDisabled(day: Dayjs, base: Dayjs): boolean {
  const text = parseInterfaceTime(day.format()).format(DAY_FORMAT);
  if (!renewDayEnd(text).isAfter(base)) return true;
  return text > base.add(RENEW_MAX_YEARS, 'year').format(DAY_FORMAT);
}

/** 从 from 到 to 延长了多久，按年、月、天拆开；不足一天的零头不计，整体不足一天时算一天。 */
export function renewSpan(from: Dayjs, to: Dayjs): RenewSpan {
  if (!to.isAfter(from)) return { days: 0, months: 0, years: 0 };
  const totalMonths = to.diff(from, 'month');
  const days = to.diff(from.add(totalMonths, 'month'), 'day');
  return {
    days: totalMonths === 0 && days === 0 ? 1 : days,
    months: totalMonths % 12,
    years: Math.floor(totalMonths / 12),
  };
}

/** 一条续费记录延长的时长：原到期时间晚于续费时刻的从原到期时间算，否则从续费时刻算。 */
export function recordSpan(record: TenantApi.RenewRecord): RenewSpan {
  const from = renewBase(record.oldExpireAt, parseInterfaceTime(record.createdAt));
  return renewSpan(from, parseInterfaceTime(record.newExpireAt));
}

/** 时长单位的单数、复数文案：没有复数变化的语言两条写成一样。 */
const SPAN_KEYS = {
  day: ['tenant.list.spanDay', 'tenant.list.spanDays'],
  month: ['tenant.list.spanMonth', 'tenant.list.spanMonths'],
  year: ['tenant.list.spanYear', 'tenant.list.spanYears'],
} as const;

export function renewUnitText(unit: keyof typeof SPAN_KEYS, n: number): string {
  const [one, many] = SPAN_KEYS[unit];
  return n === 1 ? $t(one) : $t(many, { n });
}

/** 「1 年 2 个月 5 天」：为 0 的单位不写。 */
export function renewSpanText(span: RenewSpan): string {
  const parts: [keyof typeof SPAN_KEYS, number][] = [
    ['year', span.years],
    ['month', span.months],
    ['day', span.days],
  ];
  return parts
    .filter(([, n]) => n > 0)
    .map(([unit, n]) => renewUnitText(unit, n))
    .join(' ');
}
