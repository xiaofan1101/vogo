import type { DocumentSummaryItem } from '../api';
import type { DocumentList } from './catalog';

import { computed, ref, shallowRef } from 'vue';

import { getCategoryDocumentsApi, searchDocumentsApi } from '../api';
import { appendPage, DOCUMENT_PAGE_SIZE, emptyList, hasMorePages } from './catalog';

interface SearchState {
  keyword: string;
  list: DocumentList;
}

const EMPTY_DOCUMENT_LIST: DocumentList = Object.freeze(emptyList<DocumentSummaryItem>());

/**
 * 文档中心中间一栏的文档列表：选中（点开）一个分类时才取它的第一页，「加载更多」再取下一页；取过的分类记在页面里，
 * 切回来不再重新取。搜索时列表换成搜索结果，同样按页加载；选分类或清空关键字回到分类的列表。
 */
export function useDocumentCatalog() {
  const categoryId = ref('');
  const lists = shallowRef<Readonly<Record<string, DocumentList>>>({});
  const search = shallowRef<SearchState>();
  const pending = ref(0);
  // 每次开始新的搜索或离开搜索都换一个序号，晚到的旧搜索结果按序号丢掉。
  let searchSeq = 0;

  const current = computed(
    () => search.value?.list ?? lists.value[categoryId.value] ?? EMPTY_DOCUMENT_LIST,
  );
  const documents = computed<DocumentSummaryItem[]>(() => current.value.items);
  const hasMore = computed(() => hasMorePages(current.value, DOCUMENT_PAGE_SIZE));
  const loading = computed(() => pending.value > 0);
  const searching = computed(() => search.value !== undefined);

  async function track<T>(task: () => Promise<T>): Promise<T> {
    pending.value += 1;
    try {
      return await task();
    } finally {
      pending.value -= 1;
    }
  }

  async function loadCategoryPage(id: string): Promise<void> {
    const list = lists.value[id] ?? EMPTY_DOCUMENT_LIST;
    const page = await track(() => getCategoryDocumentsApi(id, list.page + 1, DOCUMENT_PAGE_SIZE));
    // 期间同一分类又取过一页（连点「加载更多」）时以已有的为准，不重复接上。
    if ((lists.value[id] ?? EMPTY_DOCUMENT_LIST) !== list) return;
    lists.value = { ...lists.value, [id]: appendPage(list, page) };
  }

  /** 选中一个分类并退出搜索；这个分类还没取过时取它的第一页。 */
  async function selectCategory(id: string): Promise<void> {
    searchSeq += 1;
    search.value = undefined;
    categoryId.value = id;
    if (!lists.value[id]) await loadCategoryPage(id);
  }

  /** 按关键字搜索并显示第一页结果；关键字为空时退出搜索，回到当前分类。 */
  async function searchDocuments(keyword: string): Promise<void> {
    const value = keyword.trim();
    searchSeq += 1;
    if (!value) {
      search.value = undefined;
      return;
    }
    const seq = searchSeq;
    const page = await track(() => searchDocumentsApi(value, 1, DOCUMENT_PAGE_SIZE));
    if (seq !== searchSeq) return;
    search.value = { keyword: value, list: appendPage(EMPTY_DOCUMENT_LIST, page) };
  }

  async function loadMoreSearch(state: SearchState): Promise<void> {
    const seq = searchSeq;
    const page = await track(() =>
      searchDocumentsApi(state.keyword, state.list.page + 1, DOCUMENT_PAGE_SIZE),
    );
    if (seq !== searchSeq || search.value !== state) return;
    search.value = { keyword: state.keyword, list: appendPage(state.list, page) };
  }

  /** 取当前列表（搜索结果或选中的分类）的下一页。 */
  async function loadMore(): Promise<void> {
    if (!hasMore.value) return;
    if (search.value) await loadMoreSearch(search.value);
    else if (categoryId.value) await loadCategoryPage(categoryId.value);
  }

  return {
    categoryId,
    documents,
    hasMore,
    loading,
    loadMore,
    searchDocuments,
    searching,
    selectCategory,
  };
}
