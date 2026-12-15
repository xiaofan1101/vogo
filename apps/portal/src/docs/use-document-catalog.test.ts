import type { DocumentSummaryItem } from '../api';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { DOCUMENT_PAGE_SIZE } from './catalog';
import { useDocumentCatalog } from './use-document-catalog';

const api = vi.hoisted(() => ({
  getCategoryDocumentsApi: vi.fn(),
  searchDocumentsApi: vi.fn(),
}));

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  ...api,
}));

function docs(categoryId: string, from: number, count: number): DocumentSummaryItem[] {
  return Array.from({ length: count }, (_, index) => {
    const id = `${categoryId}-${from + index}`;
    return { categoryId, id, slug: id, summary: '', title: id };
  });
}

/** 按分类和页码返回一页：分类 1 有 25 篇，分类 2 有 1 篇。 */
function serveCategoryPages() {
  const totals: Record<string, number> = { '1': 25, '2': 1 };
  api.getCategoryDocumentsApi.mockImplementation(
    async (id: string, page: number, pageSize: number) => {
      const total = totals[id] ?? 0;
      const from = (page - 1) * pageSize;
      return { items: docs(id, from, Math.max(0, Math.min(pageSize, total - from))), total };
    },
  );
}

afterEach(() => {
  api.getCategoryDocumentsApi.mockReset();
  api.searchDocumentsApi.mockReset();
});

describe('document catalog', () => {
  it('loads the documents of a category when it is opened and the next page on load more', async () => {
    serveCategoryPages();
    const catalog = useDocumentCatalog();

    await catalog.selectCategory('1');
    expect(api.getCategoryDocumentsApi).toHaveBeenLastCalledWith('1', 1, DOCUMENT_PAGE_SIZE);
    expect(catalog.documents.value).toHaveLength(DOCUMENT_PAGE_SIZE);
    expect(catalog.hasMore.value).toBe(true);

    await catalog.loadMore();
    expect(api.getCategoryDocumentsApi).toHaveBeenLastCalledWith('1', 2, DOCUMENT_PAGE_SIZE);
    expect(catalog.documents.value.map((item) => item.id).at(-1)).toBe('1-24');
    expect(catalog.hasMore.value).toBe(false);

    // 切到别的分类再切回来，已取过的不再重新取。
    await catalog.selectCategory('2');
    await catalog.selectCategory('1');
    expect(api.getCategoryDocumentsApi).toHaveBeenCalledTimes(3);
    expect(catalog.documents.value).toHaveLength(25);
  });

  it('pages search results and goes back to the category when the search is cleared', async () => {
    serveCategoryPages();
    api.searchDocumentsApi.mockImplementation(async (_keyword: string, page: number) => ({
      items: docs('s', (page - 1) * DOCUMENT_PAGE_SIZE, page === 1 ? DOCUMENT_PAGE_SIZE : 3),
      total: DOCUMENT_PAGE_SIZE + 3,
    }));
    const catalog = useDocumentCatalog();
    await catalog.selectCategory('1');

    await catalog.searchDocuments('  安装  ');
    expect(api.searchDocumentsApi).toHaveBeenLastCalledWith('安装', 1, DOCUMENT_PAGE_SIZE);
    await catalog.loadMore();
    expect(api.searchDocumentsApi).toHaveBeenLastCalledWith('安装', 2, DOCUMENT_PAGE_SIZE);
    expect(catalog.documents.value).toHaveLength(DOCUMENT_PAGE_SIZE + 3);
    expect(catalog.hasMore.value).toBe(false);

    await catalog.searchDocuments(' ');
    expect(catalog.searching.value).toBe(false);
    expect(catalog.documents.value[0]?.id).toBe('1-0');
  });

  it('drops search results that arrive after the visitor already opened a category', async () => {
    serveCategoryPages();
    let answer: (value: unknown) => void = () => {};
    api.searchDocumentsApi.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    const catalog = useDocumentCatalog();

    const searching = catalog.searchDocuments('安装');
    await catalog.selectCategory('1');
    answer({ items: docs('s', 0, 1), total: 1 });
    await searching;

    expect(catalog.searching.value).toBe(false);
    expect(catalog.documents.value[0]?.id).toBe('1-0');
  });
});
