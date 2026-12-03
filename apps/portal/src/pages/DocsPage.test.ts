import type { DocumentItem } from '../api';

import { createApp, h } from 'vue';
import { createMemoryHistory, RouterView } from 'vue-router';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../api';
import { copy } from '../copy';
import { createPortalRouter } from '../router';

const api = vi.hoisted(() => ({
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
    state: { page: undefined, sections: {} },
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
  api.getDocumentDetailApi.mockReset();
  api.getDocumentTreeApi.mockReset();
});

describe('docs page', () => {
  it('titles the page with the opened document', async () => {
    api.getDocumentTreeApi.mockResolvedValue({ categories: [], documents: [GUIDE] });
    api.getDocumentDetailApi.mockResolvedValue({ item: GUIDE });
    const { host } = await openDocs('/docs/guide');

    await vi.waitFor(() => expect(host.querySelector('article h2')?.textContent).toBe('快速开始'));
    expect(document.title).toBe('快速开始 - Nova 教育');
    expect(robots()).toBeUndefined();
  });

  it('shows the 404 view for a document address that does not exist', async () => {
    api.getDocumentTreeApi.mockResolvedValue({ categories: [], documents: [GUIDE] });
    api.getDocumentDetailApi.mockRejectedValue(new ApiError('文档不存在', 400));
    const { host, router } = await openDocs('/docs/removed');

    await vi.waitFor(() => expect(host.querySelector('[data-not-found]')).not.toBeNull());
    expect(robots()).toBe('noindex');
    expect(document.title).toBe(`${copy.notFound} - Nova 教育`);

    // 换到存在的文档后恢复文档页。
    api.getDocumentDetailApi.mockResolvedValue({ item: GUIDE });
    await router.push('/docs/guide');
    await vi.waitFor(() => expect(host.querySelector('article h2')?.textContent).toBe('快速开始'));
    expect(robots()).toBeUndefined();
  });
});
