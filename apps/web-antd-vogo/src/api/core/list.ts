/** Shared paging and record-time filters. createdTo is an exclusive timestamp. */
export interface ListDateParams {
  page?: number;
  pageSize?: number;
  createdFrom?: string;
  createdTo?: string;
}
