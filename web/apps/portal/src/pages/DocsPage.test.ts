import type { DocumentCategoryItem, DocumentItem, DocumentSummaryItem } from '../api';

import { createApp, h } from 'vue';
import { createMemoryHistory, RouterView } from 'vue-router';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../api';
import { copy } from '../copy';
import { createPortalRouter } from '../router';

const api = vi.hoisted(() => ({
  getCategoryDocumentsApi: vi.fn(),
  getDocumentDetailApi: vi.fn(),
  getDocumentTreeApi: vi.fn(),
  searchDocumentsApi: vi.fn(),
}));

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  ...api,
}));
vi.mock('../site/use-site', () => ({
  useSite: () => ({
    load: async () => {},
    siteName: () => 'Nova 教育',
    state: { sections: {}, seo: undefined },
  }),
}));

const GUIDE: DocumentItem = {
  categoryId: '1',
  categoryName: '入门',
  content: '## 安装',
  id: '11',
  publishedAt: '2026-12-01T08:00:00Z',
  seoDescription: '',
  seoKeywords: '',
  seoTitle: '',
  slug: 'guide',
  sort: 1,
  summary: '五分钟完成安装',
  title: '快速开始',
};

const START: DocumentCategoryItem = {
  documentCount: 1,
  hasChildren: false,
  id: '1',
  name: '入门',
  pid: '0',
  slug: 'start',
  sort: 1,
};
const API_CATEGORY: DocumentCategoryItem = {
  documentCount: 21,
  hasChildren: true,
  id: '2',
  name: '接口',
  pid: '0',
  slug: 'api',
  sort: 2,
};
const AUTH_CATEGORY: DocumentCategoryItem = {
  documentCount: 1,
  hasChildren: false,
  id: '3',
  name: '认证',
  pid: '2',
  slug: 'auth',
  sort: 1,
};
const AUTH_DOC: DocumentItem = {
  ...GUIDE,
  categoryId: '3',
  categoryName: '认证',
  id: '31',
  slug: 'auth-login',
  summary: '令牌与会话',
  title: '登录认证',
};

function summary(item: DocumentItem): DocumentSummaryItem {
  return {
    categoryId: item.categoryId,
    id: item.id,
    slug: item.slug,
    summary: item.summary,
    title: item.title,
  };
}

function apiDocs(from: number, count: number): DocumentSummaryItem[] {
  return Array.from({ length: count }, (_, index) => ({
    categoryId: '2',
    id: `2${from + index}`,
    slug: `api-${from + index}`,
    summary: '',
    title: `接口 ${from + index}`,
  }));
}

/**
 * 目录顶层有「入门」（一篇快速开始）和「接口」（21 篇，第一页 20 篇），「接口」下面有「认证」（一篇登录认证）。
 * 详情按别名返回文档和它的分类链。
 */
function serveCatalog() {
  const levels: Record<string, DocumentCategoryItem[]> = {
    '0': [START, API_CATEGORY],
    '2': [AUTH_CATEGORY],
  };
  api.getDocumentTreeApi.mockImplementation(async (pid: string) => {
    const items = levels[pid] ?? [];
    return { items, total: items.length };
  });
  api.getCategoryDocumentsApi.mockImplementation(async (id: string, page: number) => {
    if (id === START.id) return { items: [summary(GUIDE)], total: 1 };
    if (id === AUTH_CATEGORY.id) return { items: [summary(AUTH_DOC)], total: 1 };
    return { items: page === 1 ? apiDocs(0, 20) : apiDocs(20, 1), total: 21 };
  });
  api.getDocumentDetailApi.mockImplementation(async (slug: string) => {
    if (slug === AUTH_DOC.slug) {
      return { categoryPath: [API_CATEGORY, AUTH_CATEGORY], item: AUTH_DOC };
    }
    return { categoryPath: [START], item: GUIDE };
  });
}

function catalogTexts(host: HTMLElement) {
  return [...host.querySelectorAll('.docs-tree > *')].map((node) => node.textContent.trim());
}

function currentDocument(host: HTMLElement) {
  return host.querySelector('.docs-tree [aria-current="page"]')?.textContent.trim();
}

function group(host: HTMLElement, name: string) {
  return [...host.querySelectorAll<HTMLButtonElement>('.docs-group')].find(
    (node) => node.textContent.trim() === name,
  )!;
}

const cleanup: (() => void)[] = [];

async function openDocs(path: string) {
  const router = createPortalRouter(createMemoryHistory());
  await router.push(path);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(RouterView) });
  app.use(router);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  return { host, router };
}

function robots() {
  return document.head.querySelector<HTMLMetaElement>('meta[name="robots"]')?.content;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.head.querySelectorAll('meta[name]').forEach((meta) => meta.remove());
  api.getCategoryDocumentsApi.mockReset();
  api.getDocumentDetailApi.mockReset();
  api.getDocumentTreeApi.mockReset();
  api.searchDocumentsApi.mockReset();
});

describe('docs page', () => {
  it('titles the page with the opened document', async () => {
    serveCatalog();
    const { host } = await openDocs('/docs/guide');

    await vi.waitFor(() => {
      const headings = [...host.querySelectorAll('article h1, article h2')].map(
        (heading) => heading.textContent,
      );
      expect(headings).toEqual(['快速开始', '安装']);
    });
    expect(document.title).toBe('快速开始 - Nova 教育');
    expect(robots()).toBeUndefined();
  });

  it('shows the 404 view for a document address that does not exist', async () => {
    serveCatalog();
    api.getDocumentDetailApi.mockRejectedValue(new ApiError('文档不存在', 400));
    const { host, router } = await openDocs('/docs/removed');

    await vi.waitFor(() => expect(host.querySelector('[data-not-found]')).not.toBeNull());
    expect(robots()).toBe('noindex');
    expect(document.title).toBe(`${copy.notFound} - Nova 教育`);

    // 换到存在的文档后恢复文档页。
    api.getDocumentDetailApi.mockResolvedValue({ categoryPath: [START], item: GUIDE });
    await router.push('/docs/guide');
    await vi.waitFor(() => expect(host.querySelector('article h1')?.textContent).toBe('快速开始'));
    expect(robots()).toBeUndefined();
  });

  it('keeps the document of the current address when an earlier one answers later', async () => {
    serveCatalog();
    let answerGuide: (value: unknown) => void = () => {};
    api.getDocumentDetailApi.mockImplementation((slug: string) =>
      slug === GUIDE.slug
        ? new Promise((resolve) => (answerGuide = resolve))
        : Promise.resolve({ categoryPath: [API_CATEGORY, AUTH_CATEGORY], item: AUTH_DOC }),
    );
    const { host, router } = await openDocs('/docs/guide');
    await router.push('/docs/auth-login');
    await vi.waitFor(() => expect(host.querySelector('article h1')?.textContent).toBe('登录认证'));

    answerGuide({ categoryPath: [START], item: GUIDE });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(host.querySelector('article h1')?.textContent).toBe('登录认证');
  });

  it('says the request failed instead of leaving the document blank', async () => {
    serveCatalog();
    api.getDocumentDetailApi.mockRejectedValue(new ApiError('服务暂时不可用', 503));
    const { host } = await openDocs('/docs/guide');

    await vi.waitFor(() =>
      expect(host.querySelector('[role="alert"]')?.textContent).toBe(copy.requestFailed),
    );
    expect(host.querySelector('[data-not-found]')).toBeNull();
  });

  it('expands a small catalog and opens the first document of the first category', async () => {
    serveCatalog();
    const { host } = await openDocs('/docs');

    await vi.waitFor(() => expect(host.querySelector('article h1')?.textContent).toBe('快速开始'));
    await vi.waitFor(() => expect(catalogTexts(host)).toHaveLength(25));
    // 「入门」和它的一篇；「接口」、第一页 20 篇、「加载更多」和收起的「认证」。
    expect(catalogTexts(host).slice(0, 4)).toEqual(['入门', '快速开始', '接口', '接口 0']);
    expect(catalogTexts(host).slice(-2)).toEqual([copy.loadMore, '认证']);
    expect(currentDocument(host)).toBe('快速开始');
  });

  it('expands only the opened category when there are many', async () => {
    serveCatalog();
    const roots = Array.from({ length: 9 }, (_, index) => ({
      ...START,
      id: `${index + 100}`,
      name: `分类 ${index}`,
    }));
    api.getDocumentTreeApi.mockResolvedValue({ items: [START, ...roots], total: 10 });
    const { host } = await openDocs('/docs/guide');

    await vi.waitFor(() => expect(currentDocument(host)).toBe('快速开始'));
    expect(api.getCategoryDocumentsApi).toHaveBeenCalledExactlyOnceWith(START.id, 1, 20);
  });

  it('collapses and expands a category without loading it again', async () => {
    serveCatalog();
    const { host } = await openDocs('/docs/guide');
    await vi.waitFor(() => expect(catalogTexts(host)).toHaveLength(25));
    const calls = api.getCategoryDocumentsApi.mock.calls.length;

    group(host, '入门').click();
    await vi.waitFor(() => expect(catalogTexts(host).slice(0, 2)).toEqual(['入门', '接口']));
    expect(group(host, '入门').getAttribute('aria-expanded')).toBe('false');
    group(host, '入门').click();
    await vi.waitFor(() => expect(catalogTexts(host)[1]).toBe('快速开始'));
    expect(api.getCategoryDocumentsApi).toHaveBeenCalledTimes(calls);

    host.querySelector<HTMLButtonElement>('.docs-tree .docs-more')!.click();
    await vi.waitFor(() => expect(catalogTexts(host)).toContain('接口 20'));
    expect(host.querySelector('.docs-tree .docs-more')).toBeNull();
  });

  it('opens the levels down to a linked document and links its neighbors', async () => {
    serveCatalog();
    const { host } = await openDocs('/docs/auth-login');

    await vi.waitFor(() => expect(currentDocument(host)).toBe('登录认证'));
    await vi.waitFor(() =>
      expect(host.querySelector('.docs-pager a')?.getAttribute('href')).toBe('/docs/api-19'),
    );
    expect(document.title).toBe('登录认证 - Nova 教育');
  });

  it('lists the headings of the document and adds a copy button to each code block', async () => {
    serveCatalog();
    api.getDocumentDetailApi.mockResolvedValue({
      categoryPath: [START],
      item: { ...GUIDE, content: '## 安装\n### 依赖\n```bash\nnode -v\n```' },
    });
    const { host } = await openDocs('/docs/guide');

    await vi.waitFor(() => {
      const links = [...host.querySelectorAll('.docs-outline a')];
      expect(links.map((link) => link.getAttribute('href'))).toEqual(['#h-安装', '#h-依赖']);
    });
    expect(host.querySelectorAll('pre .code-copy')).toHaveLength(1);
  });

  it('opens the search with the shortcut and goes to the chosen result', async () => {
    serveCatalog();
    api.searchDocumentsApi.mockResolvedValue({ items: [summary(AUTH_DOC)], total: 1 });
    const { host, router } = await openDocs('/docs/guide');
    await vi.waitFor(() => expect(currentDocument(host)).toBe('快速开始'));

    window.dispatchEvent(new KeyboardEvent('keydown', { ctrlKey: true, key: 'k' }));
    const dialog = host.querySelector('dialog')!;
    expect(dialog.open).toBe(true);
    const input = dialog.querySelector('input')!;
    input.value = '登录';
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(dialog.querySelector('[role="option"]')).not.toBeNull());
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));

    await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/docs/auth-login'));
    expect(dialog.open).toBe(false);
  });
});
