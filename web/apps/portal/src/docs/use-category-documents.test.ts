import type { DocumentSummaryItem } from '../api';

import { afterEach, expect, it, vi } from 'vitest';

import { DOCUMENT_PAGE_SIZE } from './catalog';
import { useCategoryDocuments } from './use-category-documents';

const api = vi.hoisted(() => ({ getCategoryDocumentsApi: vi.fn() }));

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  ...api,
}));

const TOTAL = 25;

function doc(index: number): DocumentSummaryItem {
  return { categoryId: '1', id: `${index}`, slug: `d${index}`, summary: '', title: `文档${index}` };
}

afterEach(() => api.getCategoryDocumentsApi.mockReset());

it('loads a category once, pages on demand and keeps the opened document in the list', async () => {
  api.getCategoryDocumentsApi.mockImplementation(
    async (_id: string, page: number, size: number) => {
      const from = (page - 1) * size;
      const items = Array.from({ length: Math.min(size, TOTAL - from) }, (_, i) => doc(from + i));
      return { items, total: TOTAL };
    },
  );
  const library = useCategoryDocuments();
  const ids = () => library.lists.value['1'].items.map((item) => item.id);

  expect(await library.ensure('1')).toHaveLength(DOCUMENT_PAGE_SIZE);
  await library.ensure('1');
  expect(api.getCategoryDocumentsApi).toHaveBeenCalledExactlyOnceWith('1', 1, DOCUMENT_PAGE_SIZE);

  // 打开的文档在第二页：先补到末尾，翻到那一页时不重复。
  library.include(doc(23));
  expect(ids().at(-1)).toBe('23');
  await library.loadPage('1');
  expect(ids()).toHaveLength(TOTAL);
  expect(ids().filter((id) => id === '23')).toHaveLength(1);
});
