import type { DocumentSummaryItem } from '../api';
import type { DocumentList } from './catalog';

import { computed, ref, shallowRef } from 'vue';

import { getCategoryDocumentsApi } from '../api';
import { appendPage, DOCUMENT_PAGE_SIZE, emptyList, withItem } from './catalog';

/** 各分类下的文档：展开一个分类时才取它的第一页，「加载更多」再取下一页；取过的留在页面里，不重新取。 */
export function useCategoryDocuments() {
  const lists = shallowRef<Readonly<Record<string, DocumentList>>>({});
  const pending = ref(0);
  const loading = computed(() => pending.value > 0);

  async function loadPage(categoryId: string): Promise<void> {
    const list = lists.value[categoryId];
    const current = list ?? emptyList<DocumentSummaryItem>();
    pending.value += 1;
    try {
      const page = await getCategoryDocumentsApi(categoryId, current.page + 1, DOCUMENT_PAGE_SIZE);
      // 期间同一分类又取过一页（连点「加载更多」）时以已有的为准，不重复接上。
      if (lists.value[categoryId] !== list) return;
      lists.value = { ...lists.value, [categoryId]: appendPage(current, page) };
    } finally {
      pending.value -= 1;
    }
  }

  /** 这个分类还没取过时取它的第一页，返回已取到的文档。 */
  async function ensure(categoryId: string): Promise<DocumentSummaryItem[]> {
    if (!lists.value[categoryId]) await loadPage(categoryId);
    return lists.value[categoryId]?.items ?? [];
  }

  /** 打开的文档不在已取到的页里时补到分类末尾，目录里总能看到并高亮它。 */
  function include(document: DocumentSummaryItem): void {
    const list = lists.value[document.categoryId];
    if (!list) return;
    lists.value = { ...lists.value, [document.categoryId]: withItem(list, document) };
  }

  return { ensure, include, lists, loading, loadPage };
}
