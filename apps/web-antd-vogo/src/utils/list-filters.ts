import dayjs from 'dayjs';

export type ListFilterValue = boolean | number | string | undefined;
export type ListFilterValues = Record<string, ListFilterValue>;
export interface ListFilterField {
  key: string;
  label: string;
  kind?: 'date-range' | 'select' | 'text';
  toKey?: string;
  options?: { label: string; value: number | string }[];
}

export function buildListFilterParams(values: ListFilterValues) {
  return Object.fromEntries(
    Object.entries(values)
      .map(([key, value]) => [key, typeof value === 'string' ? value.trim() : value])
      .filter(([, value]) => value !== undefined && value !== null && value !== ''),
  );
}

export function resetListFilters(values: ListFilterValues) {
  for (const key of Object.keys(values)) delete values[key];
}

/** Include the selected end second while preserving the API's exclusive upper bound. */
export function setFilterDateRange(
  values: ListFilterValues,
  fromKey: string,
  toKey: string,
  dates: [string, string] | null | undefined,
) {
  values[fromKey] = dates?.[0] ? dayjs(dates[0]).startOf('second').toISOString() : undefined;
  values[toKey] = dates?.[1]
    ? dayjs(dates[1]).startOf('second').add(1, 'second').toISOString()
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
    ? [
        dayjs(from).format('YYYY-MM-DD HH:mm:ss'),
        dayjs(to).subtract(1, 'second').format('YYYY-MM-DD HH:mm:ss'),
      ]
    : undefined;
}

/** Legacy log APIs use <=; PostgreSQL's microsecond precision includes the full end second. */
export function getInclusiveFilterRange(
  range: [string, string] | undefined,
): [string, string] | undefined {
  return range
    ? [
        dayjs(range[0]).startOf('second').toISOString(),
        dayjs(range[1]).startOf('second').toISOString().replace('.000Z', '.999999Z'),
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
      ? [{ ...item, children: children.length ? children : undefined }]
      : [];
  });
}
