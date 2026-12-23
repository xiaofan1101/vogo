import type { LargeListQuery } from '#/api/core/list';
import type { ListRequestOptions } from '#/api/request';

import { computed, getCurrentInstance, onBeforeUnmount, ref } from 'vue';

import { preferences } from '@vben/preferences';

import { $t } from '#/locales';

// 千分位按界面语言，数字固定用 0-9，和分页页码、表格数据一致（阿拉伯语默认会换成阿拉伯文数字）。
const numberFormat = computed(
  () => new Intl.NumberFormat(preferences.app.locale, { numberingSystem: 'latn' }),
);

export function formatListCount(value: number): string {
  return numberFormat.value.format(value);
}

/** 普通分页、独立分页器和未封顶的大表共用总数文案。 */
export function formatListTotal(total: number) {
  return $t('page.list.total', { total: formatListCount(total) });
}

const QUICK_JUMPER_MIN_PAGES = 10;

/** 页码条一次只显示几个页码，页数多时加上「跳至某页」。 */
export function needsQuickJumper(total: number, pageSize: number) {
  return total > pageSize * QUICK_JUMPER_MIN_PAGES;
}

/**
 * 数真实总数的请求超时。后端最多数 30 秒（pgmodel.ExactListTotalTimeout），数不完照样返回；
 * 这里比它长，留出网络和查第一页的时间，免得前端先超时弹出「请求超时」。
 */
export const EXACT_TOTAL_REQUEST_TIMEOUT_MS = 40_000;

interface ListRow {
  id: string;
}

interface ListPage {
  items: readonly ListRow[];
  total: number;
  totalCapped?: boolean;
}

interface PageParams {
  page: number;
  pageSize: number;
}

/** 当前显示的这一页：筛选和排序条件，以及首行、末行在整个列表里的序号。 */
interface LoadedPage {
  first?: string;
  firstIndex: number;
  key: string;
  last?: string;
  lastIndex: number;
}

function conditionsOf({ page: _page, pageSize: _pageSize, ...conditions }: PageParams) {
  return JSON.stringify(conditions);
}

/**
 * 大表列表（日志、会员、文件等）的总数和翻页。后端先只数到 10000 条：超过时返回 total=10000、totalCapped=true，
 * 页面显示「正在统计总数…」，再用同样的条件带 exactTotal 请求一次真实总数，拿到后页码条放开到真正的最后一页。
 * 不缓存：每次查询、翻页、刷新都重新数；同样条件下翻页时先留着上一次的总数，免得页码条缩回去。
 * 重新查询或离开页面时，取消上一次还没数完的请求，后端随之停下那条查询。
 *
 * 翻得很深也要快：请求列表时把 position 的结果一起传给后端，后端从离这一页最近的地方开始数（开头、末尾或当前页）。
 */
export function useListTotal() {
  const totalCapped = ref(false);
  const counting = ref(false);
  const exactTotal = ref<null | number>(null);
  let loaded: LoadedPage | undefined;
  let controller: AbortController | undefined;

  function cancel() {
    controller?.abort();
    controller = undefined;
    counting.value = false;
  }

  /** 请求这一页时要带上的定位参数；条件变了、第一页、总数不到 10000 条时不需要。 */
  function position(params: PageParams): LargeListQuery {
    const firstIndex = (params.page - 1) * params.pageSize;
    if (!loaded || !totalCapped.value || firstIndex === 0 || loaded.key !== conditionsOf(params)) {
      return {};
    }
    const query: LargeListQuery = {};
    if (exactTotal.value !== null) query.knownTotal = exactTotal.value;
    if (firstIndex > loaded.lastIndex && loaded.last) {
      return { ...query, anchorId: loaded.last, anchorIndex: loaded.lastIndex };
    }
    if (firstIndex + params.pageSize <= loaded.firstIndex && loaded.first) {
      return { ...query, anchorId: loaded.first, anchorIndex: loaded.firstIndex };
    }
    return query;
  }

  /**
   * 列表返回后调用：记下这一页的位置，更新分页器的总数，需要时再请求真实总数。params 是这次请求的条件（不含定位参数），
   * fetchPage 是同一个列表接口。
   */
  function update<P extends PageParams, T extends ListPage>(
    pagination: { total: number },
    params: P,
    page: T,
    fetchPage: (params: LargeListQuery & P, options: ListRequestOptions) => Promise<T>,
  ) {
    cancel();
    const key = conditionsOf(params);
    if (loaded?.key !== key || !page.totalCapped) exactTotal.value = null;
    const firstIndex = (params.page - 1) * params.pageSize;
    loaded = {
      first: page.items[0]?.id,
      firstIndex,
      key,
      last: page.items.at(-1)?.id,
      lastIndex: firstIndex + page.items.length - 1,
    };
    totalCapped.value = page.totalCapped ?? false;
    if (!totalCapped.value) {
      pagination.total = page.total;
      return;
    }
    // 真实总数没出来时，这一页是满的就至少还能往后翻一页。
    const hasNext = page.items.length === params.pageSize ? 1 : 0;
    pagination.total = exactTotal.value ?? Math.max(page.total, loaded.lastIndex + 1 + hasNext);

    const current = new AbortController();
    controller = current;
    counting.value = true;
    fetchPage(
      { ...params, exactTotal: true, page: 1 },
      { signal: current.signal, timeout: EXACT_TOTAL_REQUEST_TIMEOUT_MS },
    )
      .then((exact) => {
        if (controller !== current) return;
        exactTotal.value = exact.totalCapped ? null : exact.total;
        if (exactTotal.value !== null) pagination.total = exactTotal.value;
      })
      // 超时和出错由请求拦截器统一提示，取消不提示；没有数出来时不再显示上一次的总数。
      .catch(() => {
        if (controller === current) exactTotal.value = null;
      })
      .finally(() => {
        if (controller === current) {
          controller = undefined;
          counting.value = false;
        }
      });
  }

  // Ant Design 的 showTotal 第二个参数是本页范围，直接把这个函数传给分页器。
  function text(total: number): string {
    if (!totalCapped.value) return formatListTotal(total);
    if (exactTotal.value !== null) return formatListTotal(exactTotal.value);
    return $t(counting.value ? 'page.list.totalCounting' : 'page.list.totalUnavailable');
  }

  if (getCurrentInstance()) onBeforeUnmount(cancel);

  return { cancel, counting, exactTotal, position, text, totalCapped, update };
}
