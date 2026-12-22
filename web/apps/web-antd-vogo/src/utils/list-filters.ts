import { formatDateTime } from '@vben/utils';

import dayjs from 'dayjs';

import { parseInterfaceTime } from '#/utils/interface-time';

export type ListFilterValue = boolean | number | string | undefined;
export type ListFilterValues = Record<string, ListFilterValue>;
export interface ListFilterField {
  key: string;
  label: string;
  /** dept 用部门选择框按上级分批选部门，不预先读出全部部门。 */
  kind?: 'calendar-range' | 'date-range' | 'dept' | 'number-range' | 'select' | 'text';
  group?: 'audit' | 'business';
  integer?: boolean;
  toKey?: string;
  options?: { label: string; value: number | string }[];
}

export function buildListFilterParams(values: ListFilterValues) {
  const params: ListFilterValues = Object.fromEntries(
    Object.entries(values)
      .map(([key, value]): [string, ListFilterValue] => [
        key,
        typeof value === 'string' ? value.trim() : value,
      ])
      .filter(([, value]) => value !== undefined && value !== null && value !== ''),
  );
  const filters: Record<string, ListFilterValue | Record<string, ListFilterValue>> = {};
  for (const [key, value] of Object.entries(params)) {
    if (!key.startsWith('filter.')) continue;
    Reflect.deleteProperty(params, key);
    const [, field, bound] = key.split('.');
    if (!field) continue;
    if (bound) {
      const range = (filters[field] ??= {}) as Record<string, ListFilterValue>;
      range[bound] = value;
    } else {
      filters[field] = value;
    }
  }
  if (Object.keys(filters).length > 0) params.filters = JSON.stringify(filters);
  return params;
}

/** Business dates (for example birthdays) have no timezone or time of day. */
export function setFilterCalendarRange(
  values: ListFilterValues,
  fromKey: string,
  toKey: string,
  dates: [string, string] | undefined,
) {
  values[fromKey] = dates?.[0];
  values[toKey] = dates?.[1] ? dayjs(dates[1]).add(1, 'day').format('YYYY-MM-DD') : undefined;
}

export function getFilterCalendarRange(
  values: ListFilterValues,
  fromKey: string,
  toKey: string,
): [string, string] | undefined {
  const from = values[fromKey];
  const to = values[toKey];
  return typeof from === 'string' && typeof to === 'string'
    ? [from, dayjs(to).subtract(1, 'day').format('YYYY-MM-DD')]
    : undefined;
}

export function resetListFilters(values: ListFilterValues) {
  for (const key of Object.keys(values)) Reflect.deleteProperty(values, key);
}

/**
 * Include the selected end second while preserving the API's exclusive upper bound.
 * Picked times without an offset are wall-clock times in the interface timezone.
 */
export function setFilterDateRange(
  values: ListFilterValues,
  fromKey: string,
  toKey: string,
  dates: [string, string] | null | undefined,
) {
  values[fromKey] = dates?.[0]
    ? parseInterfaceTime(dates[0]).startOf('second').toISOString()
    : undefined;
  values[toKey] = dates?.[1]
    ? parseInterfaceTime(dates[1]).startOf('second').add(1, 'second').toISOString()
    : undefined;
}

/** Reverse the exclusive API bound without losing the user's selected time. */
export function getFilterDateRange(
  values: ListFilterValues,
  fromKey: string,
  toKey: string,
): [string, string] | undefined {
  const from = values[fromKey];
  const to = values[toKey];
  return typeof from === 'string' && typeof to === 'string'
    ? [formatDateTime(from), formatDateTime(dayjs(to).subtract(1, 'second'))]
    : undefined;
}

/** Inclusive log APIs use <=; PostgreSQL's microsecond precision includes the full end second. */
export function getInclusiveFilterRange(
  range: [string, string] | undefined,
): [string, string] | undefined {
  return range
    ? [
        parseInterfaceTime(range[0]).startOf('second').toISOString(),
        parseInterfaceTime(range[1]).startOf('second').toISOString().replace('.000Z', '.999999Z'),
      ]
    : undefined;
}

/** Keep ancestors of matching tree nodes; never filter just a paginated slice. */
export function filterListTree<T extends { children?: T[] }>(
  items: T[],
  matches: (item: T) => boolean,
): T[] {
  return items.flatMap((item) => {
    const children = item.children ? filterListTree(item.children, matches) : [];
    return matches(item) || children.length > 0
      ? [{ ...item, children: children.length > 0 ? children : undefined }]
      : [];
  });
}
