export interface ListOrder {
  sortBy?: string;
  sortDirection?: 'asc' | 'desc';
}

/** Shared paging and record-time filters. createdTo is an exclusive timestamp. */
export interface ListDateParams {
  filters?: string;
  page?: number;
  pageSize?: number;
  createdFrom?: string;
  createdTo?: string;
}
