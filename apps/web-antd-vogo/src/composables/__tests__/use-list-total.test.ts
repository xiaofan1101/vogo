import { preferences, updatePreferences } from '@vben/preferences';

import { describe, expect, it, vi } from 'vitest';

import { EXACT_TOTAL_REQUEST_TIMEOUT_MS, useListTotal } from '../use-list-total';

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) => `${key}:${JSON.stringify(params ?? {})}`,
}));

const plain = (total: number) => `共 ${total} 条`;

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((ok, fail) => {
    resolve = ok;
    reject = fail;
  });
  return { promise, reject, resolve };
}

// 大表列表的总数后端只数到 10000 条。封顶时页面先显示「统计中」，再用同样的条件请求一次真实总数，拿到后显示真实总数；
// 数不完、出错或被新的查询取消时显示「10000+」。没封顶时照旧显示页面自己的总数文字，也不多发请求。
describe('useListTotal', () => {
  it('keeps the page text and asks nothing more when the total is exact', () => {
    const listTotal = useListTotal();
    const fetchExact = vi.fn();

    listTotal.update({ total: 42, totalCapped: false }, fetchExact);

    expect(fetchExact).not.toHaveBeenCalled();
    expect(listTotal.text(42, plain)).toBe('共 42 条');
  });

  it('shows counting first and then the exact total from a second request', async () => {
    updatePreferences({ app: { locale: 'en-US' } });
    const listTotal = useListTotal();
    const exact = deferred<{ total: number; totalCapped: boolean }>();
    const fetchExact = vi.fn(() => exact.promise);

    listTotal.update({ total: 10_000, totalCapped: true }, fetchExact);

    expect(fetchExact).toHaveBeenCalledWith(
      expect.objectContaining({ timeout: EXACT_TOTAL_REQUEST_TIMEOUT_MS }),
    );
    expect(listTotal.text(10_000, plain)).toBe('page.list.totalCounting:{"total":10000}');
    exact.resolve({ total: 9_999_619, totalCapped: false });
    await vi.waitFor(() =>
      expect(listTotal.text(10_000, plain)).toBe(
        `page.list.totalExact:{"cap":10000,"total":"${new Intl.NumberFormat(preferences.app.locale).format(9_999_619)}"}`,
      ),
    );
  });

  it('falls back to the capped text when the backend gave up or the request failed', async () => {
    const listTotal = useListTotal();

    listTotal.update({ total: 10_000, totalCapped: true }, async () => ({
      total: 10_000,
      totalCapped: true,
    }));
    await vi.waitFor(() => expect(listTotal.counting.value).toBe(false));
    expect(listTotal.text(10_000)).toBe('page.list.totalCapped:{"total":10000}');

    listTotal.update({ total: 10_000, totalCapped: true }, async () => {
      throw new Error('timeout');
    });
    await vi.waitFor(() => expect(listTotal.counting.value).toBe(false));
    expect(listTotal.text(10_000)).toBe('page.list.totalCapped:{"total":10000}');
  });

  it('cancels the unfinished count when the list is queried again', async () => {
    const listTotal = useListTotal();
    const stale = deferred<{ total: number; totalCapped: boolean }>();
    let signal: AbortSignal | undefined;

    listTotal.update({ total: 10_000, totalCapped: true }, (options) => {
      signal = options.signal;
      return stale.promise;
    });
    listTotal.update({ total: 5, totalCapped: false }, vi.fn());
    stale.resolve({ total: 123_456, totalCapped: false });
    await stale.promise;

    expect(signal?.aborted).toBe(true);
    expect(listTotal.counting.value).toBe(false);
    expect(listTotal.text(5, plain)).toBe('共 5 条');
  });
});
