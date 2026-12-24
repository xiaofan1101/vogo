import type { DocumentSummaryItem } from '../api';
import type { DocumentList } from './catalog';

import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue';

import { searchDocumentsApi } from '../api';
import { appendPage, DOCUMENT_PAGE_SIZE, emptyList, hasMorePages } from './catalog';

/** 停止输入这么久后才发请求，避免每敲一个字搜一次。 */
const SEARCH_DELAY_MS = 250;

/** 文档搜索：输入停顿后按关键字取第一页，「加载更多」取下一页；晚到的旧结果丢掉。 */
export function useDocsSearch() {
  const keyword = ref('');
  /** 当前结果对应的关键字；为空表示还没有结果。 */
  const searched = ref('');
  const failed = ref(false);
  const loading = ref(false);
  const list = shallowRef<DocumentList>(emptyList<DocumentSummaryItem>());
  let sequence = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  async function fetchPage(value: string, current: DocumentList): Promise<void> {
    sequence += 1;
    const own = sequence;
    loading.value = true;
    failed.value = false;
    try {
      const page = await searchDocumentsApi(value, current.page + 1, DOCUMENT_PAGE_SIZE);
      if (own !== sequence) return;
      list.value = appendPage(current, page);
      searched.value = value;
    } catch {
      if (own === sequence) failed.value = true;
    } finally {
      if (own === sequence) loading.value = false;
    }
  }

  function reset(): void {
    sequence += 1;
    clearTimeout(timer);
    list.value = emptyList();
    searched.value = '';
    failed.value = false;
    loading.value = false;
  }

  watch(keyword, (input) => {
    clearTimeout(timer);
    const value = input.trim();
    if (!value) {
      reset();
      return;
    }
    timer = setTimeout(() => fetchPage(value, emptyList()), SEARCH_DELAY_MS);
  });
  onScopeDispose(reset);

  return {
    failed,
    hasMore: computed(() => hasMorePages(list.value, DOCUMENT_PAGE_SIZE)),
    keyword,
    loading,
    loadMore: () => fetchPage(searched.value, list.value),
    results: computed(() => list.value.items),
    searched,
  };
}
