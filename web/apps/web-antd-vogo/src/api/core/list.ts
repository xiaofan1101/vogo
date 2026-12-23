export interface ListOrder {
  sortBy?: string;
  sortDirection?: 'asc' | 'desc';
}

/** 大表列表翻页时的定位参数，由 useListTotal 生成（后端 common.LargeListQuery）。 */
export interface LargeListQuery {
  /** 为 true 时后端数真实总数（最多 30 秒）。 */
  exactTotal?: boolean;
  /** 上一次数出的真实总数，后半段从末尾倒着取。 */
  knownTotal?: number;
  /** 当前页首行或末行的 ID 和它在整个列表里的序号，接着这一行取。 */
  anchorId?: string;
  anchorIndex?: number;
}

/** Shared paging and record-time filters. createdTo is an exclusive timestamp. */
export interface ListDateParams {
  filters?: string;
  page?: number;
  pageSize?: number;
  createdFrom?: string;
  createdTo?: string;
}
