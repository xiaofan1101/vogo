import type { Dayjs } from 'dayjs';

import type { APIUsage } from '#/api/open-api';

/** 用量按 UTC 日期统计：从今天（UTC）往前数 days 天，含今天。 */
export function usageRange(now: Dayjs, days: number): { from: string; to: string } {
  const today = now.utc();
  return {
    from: today.subtract(days - 1, 'day').format('YYYY-MM-DD'),
    to: today.format('YYYY-MM-DD'),
  };
}

export type UsageTotals = Record<'denied' | 'error' | 'limited' | 'ok' | 'total', number>;

export function usageTotals(rows: APIUsage[]): UsageTotals {
  const totals: UsageTotals = { denied: 0, error: 0, limited: 0, ok: 0, total: 0 };
  for (const row of rows) {
    totals.total += row.total;
    totals.ok += row.ok;
    totals.denied += row.denied;
    totals.limited += row.limited;
    totals.error += row.error;
  }
  return totals;
}
