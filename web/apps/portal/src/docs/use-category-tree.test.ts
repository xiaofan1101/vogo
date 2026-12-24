import type { DocumentCategoryItem } from '../api';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { catalogRows, CATEGORY_PAGE_SIZE } from './catalog';
import { useCategoryTree } from './use-category-tree';

const api = vi.hoisted(() => ({ getDocumentTreeApi: vi.fn() }));

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  ...api,
}));

function category(
  id: string,
  pid: string,
  documentCount = 0,
  hasChildren = false,
): DocumentCategoryItem {
  return { documentCount, hasChildren, id, name: `分类${id}`, pid, slug: `c${id}`, sort: 0 };
}

/** 按上级返回一层：顶层有 60 个（第一页 50 个），分类 r0 下面有 a、b 两个，a 下面有 a1。 */
function serveLevels() {
  const roots = Array.from({ length: 60 }, (_, index) =>
    category(`r${index}`, '0', index === 3 ? 2 : 0, index === 0),
  );
  const children: Record<string, DocumentCategoryItem[]> = {
    '0': roots,
    a: [category('a1', 'a', 1)],
    r0: [category('a', 'r0', 0, true), category('b', 'r0', 4)],
  };
  api.getDocumentTreeApi.mockImplementation(async (pid: string, page: number, pageSize: number) => {
    const items = children[pid] ?? [];
    return { items: items.slice((page - 1) * pageSize, page * pageSize), total: items.length };
  });
}

function shownCategories(tree: ReturnType<typeof useCategoryTree>) {
  return catalogRows(tree.levels.value, {}, tree.expanded.value).flatMap((row) => {
    if (row.kind === 'category') return [`${row.category.id}@${row.depth}`];
    return row.kind === 'more-categories' ? [`more:${row.pid}`] : [];
  });
}

afterEach(() => api.getDocumentTreeApi.mockReset());

describe('category tree', () => {
  it('loads the top level first and the next level only when a category is opened', async () => {
    serveLevels();
    const tree = useCategoryTree();

    await tree.loadRoot();
    expect(api.getDocumentTreeApi).toHaveBeenCalledExactlyOnceWith('0', 1, CATEGORY_PAGE_SIZE);
    expect(shownCategories(tree).slice(0, 2)).toEqual(['r0@0', 'r1@0']);
    expect(shownCategories(tree).at(-1)).toBe('more:0');

    const first = category('r0', '0', 0, true);
    await tree.expand(first);
    expect(api.getDocumentTreeApi).toHaveBeenLastCalledWith('r0', 1, CATEGORY_PAGE_SIZE);
    expect(shownCategories(tree).slice(0, 3)).toEqual(['r0@0', 'a@1', 'b@1']);

    // 收起再展开不重新取。
    tree.collapse('r0');
    expect(shownCategories(tree)[1]).toBe('r1@0');
    await tree.expand(first);
    expect(api.getDocumentTreeApi).toHaveBeenCalledTimes(2);

    // 没有子分类的不为它发请求。
    await tree.expand(category('r1', '0', 3));
    expect(api.getDocumentTreeApi).toHaveBeenCalledTimes(2);

    await tree.loadLevel('0');
    expect(api.getDocumentTreeApi).toHaveBeenLastCalledWith('0', 2, CATEGORY_PAGE_SIZE);
    expect(shownCategories(tree)).not.toContain('more:0');
    expect(shownCategories(tree)).toHaveLength(62);
  });

  it('opens the levels down to a document category, adding ancestors that are not loaded yet', async () => {
    serveLevels();
    const tree = useCategoryTree();

    // r55 在顶层第二页，还没取到；它下面的 x 不在接口的数据里。
    await tree.reveal([category('r55', '0', 0, true), category('x', 'r55', 3)]);

    expect(api.getDocumentTreeApi).toHaveBeenCalledWith('0', 1, CATEGORY_PAGE_SIZE);
    expect(api.getDocumentTreeApi).toHaveBeenCalledWith('r55', 1, CATEGORY_PAGE_SIZE);
    const shown = shownCategories(tree);
    expect(shown.slice(-3)).toEqual(['r55@0', 'x@1', 'more:0']);

    // 翻到它真正所在的页时不重复显示。
    await tree.loadLevel('0');
    expect(shownCategories(tree).filter((item) => item.startsWith('r55@'))).toHaveLength(1);
  });

  it('picks the first category with documents, going down through the first parent when the top has none', async () => {
    serveLevels();
    const top = useCategoryTree();
    const first = await top.defaultCategory();
    expect(first?.id).toBe('r3');

    api.getDocumentTreeApi.mockReset();
    api.getDocumentTreeApi.mockImplementation(async (pid: string) => {
      const levels: Record<string, DocumentCategoryItem[]> = {
        '0': [category('empty', '0'), category('p', '0', 0, true)],
        p: [category('q', 'p', 0, true)],
        q: [category('leaf', 'q', 2)],
      };
      const items = levels[pid] ?? [];
      return { items, total: items.length };
    });
    const nested = useCategoryTree();
    const deepest = await nested.defaultCategory();
    expect(deepest?.id).toBe('leaf');
    expect(shownCategories(nested)).toEqual(['empty@0', 'p@0', 'q@1', 'leaf@2']);
  });
});
