import type { DocumentCategoryItem } from '../api';
import type { CategoryLevel } from './catalog';

import { computed, ref, shallowRef } from 'vue';

import { getDocumentTreeApi } from '../api';
import { appendPage, CATEGORY_PAGE_SIZE, emptyList, ROOT_CATEGORY, withItem } from './catalog';

/** 找默认分类时最多往下展开几层：顶层的第一页都没有文档时，沿第一个有子分类的分类往下找。 */
const DEFAULT_CATEGORY_MAX_DEPTH = 8;

/**
 * 文档页左栏的分类树：先只取顶层的第一页，点开一个分类时才取它的下一层，每层没取完时可以「加载更多」；
 * 取过的层留在页面里，收起再展开不重新取。按别名打开文档时按详情给的分类链逐层展开到文档所在的分类。
 */
export function useCategoryTree() {
  const levels = shallowRef<Readonly<Record<string, CategoryLevel>>>({});
  const expanded = shallowRef<ReadonlySet<string>>(new Set());
  const pending = ref(0);

  const loading = computed(() => pending.value > 0);

  function levelOf(pid: string): CategoryLevel {
    return levels.value[pid] ?? emptyList<DocumentCategoryItem>();
  }

  /** 取一层的下一页。 */
  async function loadLevel(pid: string): Promise<void> {
    const level = levels.value[pid];
    const current = level ?? emptyList<DocumentCategoryItem>();
    pending.value += 1;
    try {
      const page = await getDocumentTreeApi(pid, current.page + 1, CATEGORY_PAGE_SIZE);
      // 期间这一层又取过一页（连点「加载更多」）时以已有的为准。
      if (levels.value[pid] !== level) return;
      levels.value = { ...levels.value, [pid]: appendPage(current, page) };
    } finally {
      pending.value -= 1;
    }
  }

  async function loadRoot(): Promise<void> {
    if (!levels.value[ROOT_CATEGORY]) await loadLevel(ROOT_CATEGORY);
  }

  /** 展开一个分类；有子分类的，第一次展开时取它的下一层。 */
  async function expand(category: DocumentCategoryItem): Promise<void> {
    const { hasChildren, id } = category;
    if (!expanded.value.has(id)) expanded.value = new Set([...expanded.value, id]);
    if (hasChildren && !levels.value[id]) await loadLevel(id);
  }

  function collapse(id: string): void {
    if (!expanded.value.has(id)) return;
    expanded.value = new Set([...expanded.value].filter((item) => item !== id));
  }

  /**
   * 按分类链（从顶层到文档所在的分类）逐层展开，包括文档所在的分类；链上的分类不在已取到的页里时补到那一层末尾。
   */
  async function reveal(path: readonly DocumentCategoryItem[]): Promise<void> {
    await loadRoot();
    for (const category of path) {
      levels.value = { ...levels.value, [category.pid]: withItem(levelOf(category.pid), category) };
      await expand(category);
    }
  }

  /**
   * 地址里没有指定文档时默认选中的分类：顶层已取到的第一个有文档的分类；顶层都没有文档时，展开第一个有子分类的分类往下找。
   * 都没有时返回 undefined。
   */
  async function defaultCategory(): Promise<DocumentCategoryItem | undefined> {
    await loadRoot();
    let pid = ROOT_CATEGORY;
    for (let depth = 0; depth < DEFAULT_CATEGORY_MAX_DEPTH; depth += 1) {
      const items = levelOf(pid).items;
      const withDocuments = items.find((category) => category.documentCount > 0);
      if (withDocuments) return withDocuments;
      const parent = items.find((category) => category.hasChildren);
      if (!parent) return undefined;
      await expand(parent);
      pid = parent.id;
    }
    return undefined;
  }

  return {
    collapse,
    defaultCategory,
    expand,
    expanded,
    levels,
    loading,
    loadLevel,
    loadRoot,
    reveal,
  };
}
