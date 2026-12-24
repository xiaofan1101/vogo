import type { DocumentCategoryItem, DocumentSummaryItem } from '../api';
import type { CategoryLevel, DocumentList } from './catalog';

import { describe, expect, it } from 'vitest';

import {
  appendPage,
  catalogRows,
  CATEGORY_PAGE_SIZE,
  DOCUMENT_PAGE_SIZE,
  emptyList,
  hasMorePages,
  neighborDocuments,
  withItem,
} from './catalog';

function category(id: string, pid = '0', hasChildren = false): DocumentCategoryItem {
  return { documentCount: 0, hasChildren, id, name: `分类${id}`, pid, slug: `c${id}`, sort: 0 };
}

function doc(id: string): DocumentSummaryItem {
  return { categoryId: '1', id, slug: `d${id}`, summary: '', title: `文档${id}` };
}

function level(items: DocumentCategoryItem[], total = items.length): CategoryLevel {
  return { items, page: 1, total };
}

function documents(ids: string[], total = ids.length): DocumentList {
  return { items: ids.map((id) => doc(id)), page: 1, total };
}

function rowKeys(rows: ReturnType<typeof catalogRows>) {
  return rows.map((row) => {
    if (row.kind === 'category') return `${row.category.id}@${row.depth}`;
    if (row.kind === 'document') return `doc:${row.document.id}@${row.depth}`;
    return row.kind === 'more-documents'
      ? `more-docs:${row.categoryId}@${row.depth}`
      : `more:${row.pid}@${row.depth}`;
  });
}

describe('document catalog rows', () => {
  it('lists the documents and then the children of expanded categories, with a load more row per unfinished list', () => {
    const levels = {
      '0': level([category('1', '0', true), category('2', '0', true)], CATEGORY_PAGE_SIZE + 1),
      '1': level([category('11', '1', true), category('12', '1')]),
      '11': level([category('111', '11')], CATEGORY_PAGE_SIZE + 5),
      '2': level([category('21', '2')]),
    };
    const lists = {
      '1': documents(['a', 'b'], DOCUMENT_PAGE_SIZE + 1),
      '11': documents(['c']),
      '2': documents(['z']),
    };

    const rows = catalogRows(levels, lists, new Set(['1', '11']));

    // 分类 2 的文档和下一层取过但收起了，不显示。
    expect(rowKeys(rows)).toEqual([
      '1@0',
      'doc:a@1',
      'doc:b@1',
      'more-docs:1@1',
      '11@1',
      'doc:c@2',
      '111@2',
      'more:11@2',
      '12@1',
      '2@0',
      'more:0@0',
    ]);
    expect(rows[0]).toMatchObject({ expanded: true, kind: 'category' });
  });

  it('never repeats a category even if the data loops', () => {
    const levels = {
      '0': level([category('1', '0', true)]),
      '1': level([category('2', '1', true)]),
      '2': level([category('1', '2', true)]),
    };

    expect(rowKeys(catalogRows(levels, {}, new Set(['1', '2'])))).toEqual(['1@0', '2@1']);
  });

  it('finds the previous and next documents across categories', () => {
    const levels = { '0': level([category('1'), category('2')]) };
    const lists = { '1': documents(['a', 'b']), '2': documents(['c']) };
    const rows = catalogRows(levels, lists, new Set(['1', '2']));

    expect(neighborDocuments(rows, 'b')).toEqual({ next: doc('c'), previous: doc('a') });
    expect(neighborDocuments(rows, 'a').previous).toBeUndefined();
    expect(neighborDocuments(rows, 'c').next).toBeUndefined();
    expect(neighborDocuments(rows, 'missing')).toEqual({});
  });
});

describe('paged lists', () => {
  it('appends pages without changing the loaded list and drops an item seen on the previous page', () => {
    const first = appendPage(emptyList<DocumentSummaryItem>(), {
      items: [doc('1'), doc('2')],
      total: 4,
    });
    const second = appendPage(first, { items: [doc('2'), doc('3')], total: 4 });

    expect(first.items.map((item) => item.id)).toEqual(['1', '2']);
    expect(second).toEqual({ items: [doc('1'), doc('2'), doc('3')], page: 2, total: 4 });
  });

  it('adds an item that is not loaded yet to the end and keeps the list when it is already there', () => {
    const list = level([category('1'), category('2')], 80);

    const added = withItem(list, category('70'));

    expect(added.items.map((item) => item.id)).toEqual(['1', '2', '70']);
    expect(added.page).toBe(1);
    expect(list.items).toHaveLength(2);
    expect(withItem(list, category('2'))).toBe(list);
  });

  it('stops loading once the fetched pages cover the total, including the capped total', () => {
    expect(hasMorePages(emptyList(), DOCUMENT_PAGE_SIZE)).toBe(false);
    expect(hasMorePages({ items: [], page: 1, total: 21 }, DOCUMENT_PAGE_SIZE)).toBe(true);
    expect(hasMorePages({ items: [], page: 2, total: 21 }, DOCUMENT_PAGE_SIZE)).toBe(false);
    // 总数封顶在 10000：翻到第 10000 条为止，接口也拒绝更后面的页。
    expect(hasMorePages({ items: [], page: 199, total: 10_000 }, CATEGORY_PAGE_SIZE)).toBe(true);
    expect(hasMorePages({ items: [], page: 200, total: 10_000 }, CATEGORY_PAGE_SIZE)).toBe(false);
  });
});
