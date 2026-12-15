import type { ListRequestOptions } from '#/api/request';

import { getCurrentInstance, onBeforeUnmount, ref } from 'vue';

import { preferences } from '@vben/preferences';

import { $t } from '#/locales';

/**
 * 数真实总数的请求超时。后端最多数 10 秒（pgmodel.ExactListTotalTimeout），数不完照样按封顶返回；
 * 这里比它长，留出网络和查这一页的时间，免得前端先超时弹出「请求超时」。
 */
export const EXACT_TOTAL_REQUEST_TIMEOUT_MS = 20_000;

interface ListPage {
  total: number;
  totalCapped?: boolean;
}

/**
 * 大表列表（日志、会员、文件等）的总数。后端只数到 10000 条：超过时返回 total=10000、totalCapped=true，
 * 也只能翻看前 10000 条。这时页面先显示「10000+ 条，正在统计总数」，再用同样的条件带 exactTotal 请求一次真实总数
 * （后端最多数 10 秒），拿到后显示真实总数；数不完、出错或被取消仍显示「10000+」。不缓存：每次查询都重新数。
 * 重新查询（改筛选、翻页、刷新）或离开页面时，取消上一次还没数完的请求，后端随之停下那条查询。
 * 分页器的 total 仍用接口返回的 total（最多 10000），翻页范围不变。
 */
export function useListTotal() {
  const totalCapped = ref(false);
  const counting = ref(false);
  const exactTotal = ref<null | number>(null);
  let controller: AbortController | undefined;

  function cancel() {
    controller?.abort();
    controller = undefined;
    counting.value = false;
  }

  /**
   * 列表返回后调用。fetchExact 用同样的条件请求一次真实总数：参数加 exactTotal: true，
   * 第二个参数传 exactTotalRequest(signal)。
   */
  function update<T extends ListPage>(
    page: T,
    fetchExact: (options: ListRequestOptions) => Promise<T>,
  ) {
    cancel();
    exactTotal.value = null;
    totalCapped.value = page.totalCapped ?? false;
    if (!totalCapped.value) return;
    const current = new AbortController();
    controller = current;
    counting.value = true;
    fetchExact({ signal: current.signal, timeout: EXACT_TOTAL_REQUEST_TIMEOUT_MS })
      .then((exact) => {
        if (controller === current && !exact.totalCapped) exactTotal.value = exact.total;
      })
      // 取消、超时、出错都保持「10000+」；超时和出错由请求拦截器统一提示，取消不提示。
      .catch(() => undefined)
      .finally(() => {
        if (controller === current) {
          controller = undefined;
          counting.value = false;
        }
      });
  }

  /** 分页左侧的总数文字。plain 是页面自己的「共 N 条」写法，总数没封顶时用它。 */
  function text(total: number, plain?: (total: number) => string): string {
    if (!totalCapped.value) return plain ? plain(total) : '';
    if (exactTotal.value !== null) {
      return $t('page.list.totalExact', {
        cap: total,
        total: new Intl.NumberFormat(preferences.app.locale).format(exactTotal.value),
      });
    }
    if (counting.value) return $t('page.list.totalCounting', { total });
    return $t('page.list.totalCapped', { total });
  }

  if (getCurrentInstance()) onBeforeUnmount(cancel);

  return { cancel, counting, exactTotal, text, totalCapped, update };
}
