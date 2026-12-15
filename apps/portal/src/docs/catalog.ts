import type { DocumentCategoryItem, DocumentSummaryItem } from '../api';

/** 文档列表每次取的条数：点开分类取第一页，「加载更多」再取下一页（接口上限 50）。 */
export const DOCUMENT_PAGE_SIZE = 20;

/** 目录每层每次取的分类数，等于接口的上限 50（门户匿名列表每页最多 50 条）。 */
export const CATEGORY_PAGE_SIZE = 50;

/** 顶层分类的上级编号。 */
export const ROOT_CATEGORY = '0';

/** 按页取到的一组数据：page 是已取到第几页，total 是接口最近一次给的总数（最多 10000）。 */
export interface PagedList<T> {
  items: T[];
  page: number;
  total: number;
}

export type DocumentList = PagedList<DocumentSummaryItem>;
export type CategoryLevel = PagedList<DocumentCategoryItem>;

/** 目录左栏的一行：一个分类，或者某一层的「加载更多」。 */
export type CatalogRow =
  | { category: DocumentCategoryItem; depth: number; expanded: boolean; kind: 'category' }
  | { depth: number; kind: 'more'; pid: string };

export function emptyList<T>(): PagedList<T> {
  return { items: [], page: 0, total: 0 };
}

/**
 * 接上新取到的一页，返回新的列表，不改传入的列表。翻页期间有新内容时，同一项可能在相邻两页各出现一次，按编号去重。
 */
export function appendPage<T extends { id: string }>(
  list: PagedList<T>,
  page: { items: readonly T[]; total: number },
): PagedList<T> {
  const seen = new Set(list.items.map((item) => item.id));
  return {
    items: [...list.items, ...page.items.filter((item) => !seen.has(item.id))],
    page: list.page + 1,
    total: page.total,
  };
}

/** 还有没取到的页。按已取的页数算，不按条数：去重、补进来的项会让条数和总数对不上。 */
export function hasMorePages(list: PagedList<unknown>, pageSize: number): boolean {
  return list.page * pageSize < list.total;
}

/** 把还没翻到的一项补进列表末尾（按别名打开深处的文档时，要显示它所在分类的上级），已有时原样返回。 */
export function withItem<T extends { id: string }>(list: PagedList<T>, item: T): PagedList<T> {
  if (list.items.some((existing) => existing.id === item.id)) return list;
  return { ...list, items: [...list.items, item] };
}

/**
 * 按已取到的各层和展开状态排出左栏：父分类后面紧跟它展开的子分类，每层没取完时在末尾放一行「加载更多」。
 * 数据里万一有环，同一个分类只出现一次。
 */
export function catalogRows(
  levels: Readonly<Record<string, CategoryLevel>>,
  expanded: ReadonlySet<string>,
): CatalogRow[] {
  const rows: CatalogRow[] = [];
  const visited = new Set<string>();
  const walk = (pid: string, depth: number) => {
    const level = levels[pid];
    if (!level) return;
    for (const category of level.items) {
      if (visited.has(category.id)) continue;
      visited.add(category.id);
      const isExpanded = expanded.has(category.id);
      rows.push({ category, depth, expanded: isExpanded, kind: 'category' });
      if (isExpanded) walk(category.id, depth + 1);
    }
    if (hasMorePages(level, CATEGORY_PAGE_SIZE)) rows.push({ depth, kind: 'more', pid });
  };
  walk(ROOT_CATEGORY, 0);
  return rows;
}
