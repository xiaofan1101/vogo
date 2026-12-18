import type { ArticleDetail } from '../api';

import { createApp, h } from 'vue';
import { createMemoryHistory, RouterView } from 'vue-router';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../api';
import { copy } from '../copy';
import { createPortalRouter } from '../router';

const getArticleDetailApi = vi.hoisted(() => vi.fn());

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  getArticleDetailApi,
}));
vi.mock('../site/use-site', () => ({
  useSite: () => ({
    load: async () => {},
    siteName: () => 'Nova 教育',
    state: { sections: {}, seo: undefined },
  }),
}));

const ARTICLE: ArticleDetail = {
  content: '## 更新内容',
  cover: '',
  id: '1',
  publishedAt: '2026-12-01T08:00:00Z',
  seoDescription: '',
  seoTitle: '',
  slug: 'release',
  summary: '本次版本的主要变化',
  title: '版本发布',
};

const cleanup: (() => void)[] = [];

async function openArticle(slug: string) {
  const router = createPortalRouter(createMemoryHistory());
  await router.push(`/news/${slug}`);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(RouterView) });
  app.use(router);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  return host;
}

function robots() {
  return document.head.querySelector<HTMLMetaElement>('meta[name="robots"]')?.content;
}

function description() {
  return document.head.querySelector<HTMLMetaElement>('meta[name="description"]')?.content;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.head.querySelectorAll('meta[name]').forEach((meta) => meta.remove());
  getArticleDetailApi.mockReset();
});

describe('news detail page', () => {
  it('titles the page with the article and uses its summary as the description', async () => {
    getArticleDetailApi.mockResolvedValue({ item: ARTICLE });
    const host = await openArticle('release');

    await vi.waitFor(() => expect(host.querySelector('h1')?.textContent).toBe('版本发布'));
    expect(host.querySelector('article h2')?.textContent).toBe('更新内容');
    expect(getArticleDetailApi).toHaveBeenCalledWith('release');
    expect(document.title).toBe('版本发布 - Nova 教育');
    expect(description()).toBe('本次版本的主要变化');
    expect(robots()).toBeUndefined();
  });

  it('prefers the article SEO title and description', async () => {
    getArticleDetailApi.mockResolvedValue({
      item: { ...ARTICLE, seoDescription: '5.7 版本更新说明', seoTitle: 'Nova 5.7 发布' },
    });
    const host = await openArticle('release');

    await vi.waitFor(() => expect(host.querySelector('h1')).not.toBeNull());
    expect(document.title).toBe('Nova 5.7 发布 - Nova 教育');
    expect(description()).toBe('5.7 版本更新说明');
  });

  it('shows the publish date in the visitor time zone', async () => {
    // 后端返回 UTC 的 RFC 3339；直接截取前 10 位得到的是 UTC 日期，东八区访客会看到前一天。
    const publishedAt = '2026-12-01T23:30:00Z';
    getArticleDetailApi.mockResolvedValue({ item: { ...ARTICLE, publishedAt } });
    const host = await openArticle('release');

    await vi.waitFor(() => expect(host.querySelector('h1')).not.toBeNull());
    expect(host.querySelector('.news-detail small')?.textContent).toBe(
      new Date(publishedAt).toLocaleDateString('sv-SE'),
    );
  });

  it('shows the 404 view when the article does not exist', async () => {
    getArticleDetailApi.mockRejectedValue(new ApiError('文章不存在', 400));
    const host = await openArticle('gone');

    await vi.waitFor(() => expect(host.querySelector('[data-not-found]')).not.toBeNull());
    expect(host.querySelector('h1')?.textContent).toBe(copy.notFound);
    expect(host.querySelector('[role="alert"]')).toBeNull();
    expect(robots()).toBe('noindex');
    expect(document.title).toBe(`${copy.notFound} - Nova 教育`);
  });

  it('reports a failed request instead of a missing article when the service fails', async () => {
    getArticleDetailApi.mockRejectedValue(new ApiError(copy.requestFailed, 502));
    const host = await openArticle('release');

    await vi.waitFor(() =>
      expect(host.querySelector('[role="alert"]')?.textContent).toBe(copy.requestFailed),
    );
    expect(host.querySelector('[data-not-found]')).toBeNull();
    expect(robots()).toBeUndefined();
  });
});
