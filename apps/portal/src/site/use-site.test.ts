import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { describe, expect, it, vi } from 'vitest';

vi.mock('../api', () => ({
  getDocumentTreeApi: async () => ({ categories: [], documents: [] }),
  getHomeDataApi: async () => ({
    articles: [],
    blocks: [],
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

  it('uses the tenant brand color and tab icon', async () => {
    const { useSite } = await import('./use-site');
    await useSite().load();

    expect(useSite().state.brandColor).toBe('#10b981');
    expect(document.querySelector('link[rel="icon"]')?.getAttribute('href')).toBe('/nova.ico');
  });
});
