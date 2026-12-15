import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { describe, expect, it, vi } from 'vitest';

vi.mock('../api', () => ({
  getHomeDataApi: async () => ({
    articles: [],
    blocks: [],
    hasDocs: true,
    seo: { seoDescription: '', seoKeywords: '', seoTitle: '' },
    site: {
      favicon: '/nova.ico',
      name: 'Nova 教育',
      primaryColor: '#10b981',
      systemName: 'Nova 教育',
      template: 'clean',
    },
  }),
}));

describe('site document meta', () => {
  it('ships a neutral html shell with a non-empty default title', () => {
    const html = readFileSync(resolve(import.meta.dirname, '../../index.html'), 'utf8');
    expect(html).not.toMatch(/Vogo/i);
    expect(html).toMatch(/<title>[^<\s][^<]*<\/title>/);
  });

  it('leaves the page title and description to the routed pages', async () => {
    document.title = '文章 - Nova 教育';

    const { useSite } = await import('./use-site');
    await useSite().load();

    expect(document.title).toBe('文章 - Nova 教育');
    expect(useSite().siteName()).toBe('Nova 教育');
  });

  it('shows the documentation entry from the home data without loading the catalog', async () => {
    const { useSite } = await import('./use-site');
    await useSite().load();

    // 接口模拟里没有文档目录接口：useSite 取了目录就会报错。
    expect(useSite().state.hasDocs).toBe(true);
  });

  it('uses the tenant brand color and tab icon', async () => {
    const { useSite } = await import('./use-site');
    await useSite().load();

    expect(useSite().state.brandColor).toBe('#10b981');
    expect(document.querySelector('link[rel="icon"]')?.getAttribute('href')).toBe('/nova.ico');
  });
});
