import { preferences, updatePreferences } from '@vben/preferences';

import { describe, expect, it, vi } from 'vitest';

import { EXACT_TOTAL_REQUEST_TIMEOUT_MS, useListTotal } from '../use-list-total';

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) => `${key}:${JSON.stringify(params ?? {})}`,
}));

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((ok, fail) => {
    resolve = ok;
    reject = fail;
  });
  return { promise, reject, resolve };
}

interface Page {
  items: { id: string }[];
  total: number;
  totalCapped?: boolean;
}

const PAGE_SIZE = 10;

/** 第 page 页的一整页数据，编号就是它在列表里的序号。 */
function fullPage(page: number, extra: Partial<Page> = {}): Page {
  return {
    items: Array.from({ length: PAGE_SIZE }, (_, index) => ({
      id: String((page - 1) * PAGE_SIZE + index),
    })),
    total: 10_000,
    totalCapped: true,
    ...extra,
  };
}

function setup() {
  updatePreferences({ app: { locale: 'en-US' } });
  const pagination = { total: 0 };
  const listTotal = useListTotal();
  const params = (page: number, keyword = 'a') => ({ keyword, page, pageSize: PAGE_SIZE });
  return { listTotal, pagination, params };
}

// 大表列表的总数后端先只数到 10000 条。超过时页面显示「统计中」，再用同样的条件请求一次真实总数，拿到后页码条放开到
// 真正的最后一页。未超过时直接显示，也不多发请求。
describe('useListTotal', () => {
  it('shows the total without a second request for ordinary and empty lists', () => {
    const { listTotal, pagination, params } = setup();
    const fetchPage = vi.fn();

    listTotal.update(
      pagination,
      params(1),
      fullPage(1, { total: 2345, totalCapped: false }),
      fetchPage,
    );
    expect(pagination.total).toBe(2345);
    expect(listTotal.text(2345)).toBe('page.list.total:{"total":"2,345"}');
    listTotal.update(pagination, params(1), { items: [], total: 0 }, fetchPage);
    expect(pagination.total).toBe(0);
    expect(listTotal.text(0)).toBe('page.list.total:{"total":"0"}');

    expect(fetchPage).not.toHaveBeenCalled();
  });

  it('writes totals with the same digits as the page numbers in every language', () => {
    const listTotal = useListTotal();
    const locale = preferences.app.locale;

    try {
      updatePreferences({ app: { locale: 'ar-EG' } });
      expect(listTotal.text(10_000)).toBe('page.list.total:{"total":"10,000"}');
    } finally {
      updatePreferences({ app: { locale } });
    }
  });

  it('counts first and then opens the pager up to the last real page', async () => {
    const { listTotal, pagination, params } = setup();
    const exact = deferred<Page>();
    const fetchPage = vi.fn((_params: unknown, _options: unknown) => exact.promise);

    listTotal.update(pagination, params(1), fullPage(1), fetchPage);

    expect(fetchPage).toHaveBeenCalledWith(
      { exactTotal: true, keyword: 'a', page: 1, pageSize: PAGE_SIZE },
      expect.objectContaining({ timeout: EXACT_TOTAL_REQUEST_TIMEOUT_MS }),
    );
    expect(pagination.total).toBe(10_000);
    expect(listTotal.text(10_000)).toBe('page.list.totalCounting:{}');
    exact.resolve(fullPage(1, { total: 9_999_619, totalCapped: false }));
    await vi.waitFor(() => expect(pagination.total).toBe(9_999_619));
    expect(listTotal.text(9_999_619)).toBe('page.list.total:{"total":"9,999,619"}');
  });

  it('keeps the pager while turning pages and counts again every time', async () => {
    const { listTotal, pagination, params } = setup();
    const totals = [50_000, 50_003];
    const fetchPage = vi.fn(async () => fullPage(1, { total: totals.shift(), totalCapped: false }));
    listTotal.update(pagination, params(1), fullPage(1), fetchPage);
    await vi.waitFor(() => expect(pagination.total).toBe(50_000));

    listTotal.update(pagination, params(4000), fullPage(4000), fetchPage);

    expect(pagination.total).toBe(50_000);
    expect(listTotal.text(50_000)).toBe('page.list.total:{"total":"50,000"}');
    await vi.waitFor(() => expect(pagination.total).toBe(50_003));
    expect(fetchPage).toHaveBeenCalledTimes(2);
  });

  it('drops the previous total as soon as the conditions change', async () => {
    const { listTotal, pagination, params } = setup();
    listTotal.update(pagination, params(1), fullPage(1), async () =>
      fullPage(1, { total: 50_000, totalCapped: false }),
    );
    await vi.waitFor(() => expect(pagination.total).toBe(50_000));

    listTotal.update(pagination, params(1, 'b'), fullPage(1), () => new Promise(() => {}));

    expect(pagination.total).toBe(10_000);
    expect(listTotal.text(10_000)).toBe('page.list.totalCounting:{}');
  });

  it.each([
    ['gave up', async () => fullPage(1)],
    [
      'failed',
      async () => {
        throw new Error('timeout');
      },
    ],
  ])('says so when the count %s and still lets the next page open', async (_, fetchPage) => {
    const { listTotal, pagination, params } = setup();

    listTotal.update(pagination, params(1000), fullPage(1000), fetchPage);
    await vi.waitFor(() => expect(listTotal.counting.value).toBe(false));

    expect(listTotal.text(10_000)).toBe('page.list.totalUnavailable:{}');
    expect(pagination.total).toBe(10_001);
  });

  it('cancels the unfinished count when the list is queried again', async () => {
    const { listTotal, pagination, params } = setup();
    const stale = deferred<Page>();
    let signal: AbortSignal | undefined;

    listTotal.update(pagination, params(1), fullPage(1), (_params, options) => {
      signal = options.signal;
      return stale.promise;
    });
    listTotal.update(pagination, params(1), { items: [{ id: '1' }], total: 1 }, vi.fn());
    stale.resolve(fullPage(1, { total: 123_456, totalCapped: false }));
    await stale.promise;

    expect(signal?.aborted).toBe(true);
    expect(listTotal.counting.value).toBe(false);
    expect(pagination.total).toBe(1);
  });
});

// 翻得很深时，把真实总数和当前页首行或末行的位置告诉后端，让它从最近的地方开始数。
describe('useListTotal position', () => {
  async function onPage(page: number) {
    const context = setup();
    context.listTotal.update(context.pagination, context.params(page), fullPage(page), async () =>
      fullPage(1, { total: 90_000, totalCapped: false }),
    );
    await vi.waitFor(() => expect(context.pagination.total).toBe(90_000));
    return context;
  }

  it.each([
    ['the next page', 501, { anchorId: '4999', anchorIndex: 4999 }],
    ['a later page', 900, { anchorId: '4999', anchorIndex: 4999 }],
    ['the previous page', 499, { anchorId: '4990', anchorIndex: 4990 }],
    ['the same page again', 500, {}],
  ])('continues from the current page for %s', async (_, target, anchor) => {
    const { listTotal, params } = await onPage(500);

    expect(listTotal.position(params(target))).toEqual({ knownTotal: 90_000, ...anchor });
  });

  it('sends nothing for the first page or after the conditions changed', async () => {
    const { listTotal, params } = await onPage(500);

    expect(listTotal.position(params(1))).toEqual({});
    expect(listTotal.position(params(501, 'b'))).toEqual({});
  });

  it('sends nothing for lists that are fully counted', () => {
    const { listTotal, pagination, params } = setup();
    listTotal.update(
      pagination,
      params(1),
      fullPage(1, { total: 30, totalCapped: false }),
      vi.fn(),
    );

    expect(listTotal.position(params(2))).toEqual({});
  });
});
