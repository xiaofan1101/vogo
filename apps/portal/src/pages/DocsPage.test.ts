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

function sidebarTexts(host: HTMLElement) {
  return [...host.querySelectorAll('.docs-sidebar button')].map((node) => node.textContent?.trim());
}

function listedTitles(host: HTMLElement) {
  return [...host.querySelectorAll('.docs-list strong')].map((node) => node.textContent);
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
});

describe('docs page', () => {
  it('titles the page with the opened document', async () => {
    serveCatalog();
    const { host } = await openDocs('/docs/guide');

    await vi.waitFor(() => {
      const headings = [...host.querySelectorAll('article h2')].map(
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
    await vi.waitFor(() => expect(host.querySelector('article h2')?.textContent).toBe('快速开始'));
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
    await vi.waitFor(() => expect(host.querySelector('article h2')?.textContent).toBe('登录认证'));

    answerGuide({ categoryPath: [START], item: GUIDE });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(host.querySelector('article h2')?.textContent).toBe('登录认证');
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

  it('lists the top level first and opens the first document of the first category', async () => {
    serveCatalog();
    const { host } = await openDocs('/docs');

    await vi.waitFor(() => expect(host.querySelector('article h2')?.textContent).toBe('快速开始'));
    expect(sidebarTexts(host)).toEqual(['入门1', '接口21']);
    // 只取了顶层和默认分类的第一页；别的分类、下一层点开时才取。
    expect(api.getDocumentTreeApi).toHaveBeenCalledExactlyOnceWith('0', 1, 50);
    expect(api.getCategoryDocumentsApi).toHaveBeenCalledExactlyOnceWith(START.id, 1, 20);
    expect(api.getDocumentDetailApi).toHaveBeenCalledWith(GUIDE.slug);
    expect(host.querySelector('.docs-list button.active strong')?.textContent).toBe('快速开始');
  });

  it('opens a category with its next level and loads more documents on demand', async () => {
    serveCatalog();
    const { host } = await openDocs('/docs/guide');
    await vi.waitFor(() => expect(listedTitles(host)).toEqual(['快速开始']));

    host.querySelectorAll<HTMLButtonElement>('.docs-sidebar button')[1]?.click();
    await vi.waitFor(() => expect(listedTitles(host)).toHaveLength(20));
    expect(api.getCategoryDocumentsApi).toHaveBeenLastCalledWith(API_CATEGORY.id, 1, 20);
    expect(api.getDocumentTreeApi).toHaveBeenLastCalledWith(API_CATEGORY.id, 1, 50);
    await vi.waitFor(() => expect(sidebarTexts(host)).toEqual(['入门1', '接口21', '认证1']));
    expect(host.querySelectorAll('.docs-sidebar button')[1]?.getAttribute('aria-expanded')).toBe(
      'true',
    );

    host.querySelector<HTMLButtonElement>('.docs-list .docs-more')?.click();
    await vi.waitFor(() => expect(listedTitles(host)).toHaveLength(21));
    expect(api.getCategoryDocumentsApi).toHaveBeenLastCalledWith(API_CATEGORY.id, 2, 20);
    expect(host.querySelector('.docs-list .docs-more')).toBeNull();

    // 再点已选中、已展开的分类收起它，不重新取。
    host.querySelectorAll<HTMLButtonElement>('.docs-sidebar button')[1]?.click();
    await vi.waitFor(() => expect(sidebarTexts(host)).toEqual(['入门1', '接口21']));
    expect(api.getDocumentTreeApi).toHaveBeenCalledTimes(2);
  });

  it('opens the levels down to the category of a linked document and highlights it', async () => {
    serveCatalog();
    const { host } = await openDocs('/docs/auth-login');

    await vi.waitFor(() => expect(listedTitles(host)).toEqual(['登录认证']));
    expect(sidebarTexts(host)).toEqual(['入门1', '接口21', '认证1']);
    expect(host.querySelector('.docs-sidebar button.active')?.textContent?.trim()).toBe('认证1');
    expect(host.querySelector('.docs-list button.active strong')?.textContent).toBe('登录认证');
    expect(document.title).toBe('登录认证 - Nova 教育');
  });
});
