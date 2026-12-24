import type { DocumentSummaryItem } from '../api';

import { effectScope, nextTick } from 'vue';

import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { DOCUMENT_PAGE_SIZE } from './catalog';
import { useDocsSearch } from './use-docs-search';

const api = vi.hoisted(() => ({ searchDocumentsApi: vi.fn() }));

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  ...api,
}));

function doc(id: string): DocumentSummaryItem {
  return { categoryId: '1', id, slug: id, summary: '', title: id };
}

const scope = effectScope();

async function type(search: ReturnType<typeof useDocsSearch>, value: string) {
  search.keyword.value = value;
  await nextTick();
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  api.searchDocumentsApi.mockReset();
});

it('searches once the visitor stops typing and pages the results', async () => {
  api.searchDocumentsApi.mockImplementation(async (keyword: string, page: number) => ({
    items: [doc(`${keyword}-${page}`)],
    total: DOCUMENT_PAGE_SIZE + 1,
  }));
  const search = scope.run(() => useDocsSearch())!;

  await type(search, '安');
  await type(search, ' 安装 ');
  await vi.runAllTimersAsync();
  expect(api.searchDocumentsApi).toHaveBeenCalledExactlyOnceWith('安装', 1, DOCUMENT_PAGE_SIZE);
  expect(search.hasMore.value).toBe(true);

  await search.loadMore();
  expect(search.results.value.map((item) => item.id)).toEqual(['安装-1', '安装-2']);
  expect(search.hasMore.value).toBe(false);
});

it('drops answers that arrive after the keyword was cleared and reports failures', async () => {
  let answer: (value: unknown) => void = () => {};
  api.searchDocumentsApi.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
  const search = scope.run(() => useDocsSearch())!;

  await type(search, '安装');
  await vi.runAllTimersAsync();
  await type(search, '');
  answer({ items: [doc('late')], total: 1 });
  await vi.runAllTimersAsync();
  expect(search.results.value).toEqual([]);
  expect(search.searched.value).toBe('');

  api.searchDocumentsApi.mockRejectedValueOnce(new Error('offline'));
  await type(search, '备份');
  await vi.runAllTimersAsync();
  expect(search.failed.value).toBe(true);
  expect(search.loading.value).toBe(false);
});
