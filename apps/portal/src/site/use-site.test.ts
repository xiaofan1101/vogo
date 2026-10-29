import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { describe, expect, it, vi } from 'vitest';

vi.mock('../api', () => ({
  getDocumentTreeApi: async () => ({ categories: [], documents: [] }),
  getHomeDataApi: async () => ({
    articles: [],
    blocks: [],
    page: { id: '', seoDescription: '', seoTitle: '' },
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
  it('ships a neutral html shell without platform branding', () => {
    const html = readFileSync(resolve(__dirname, '../../index.html'), 'utf8');
    expect(html).not.toMatch(/Vogo/i);
  });

  it('uses the tenant name and drops stale descriptions when SEO is empty', async () => {
    const meta = document.createElement('meta');
    meta.name = 'description';
    meta.content = 'stale platform description';
    document.head.append(meta);
    document.title = 'stale';

    const { useSite } = await import('./use-site');
    await useSite().load();

    expect(document.title).toBe('Nova 教育');
    expect(document.querySelector('meta[name="description"]')).toBeNull();
  });

  it('uses the tenant brand color and tab icon', async () => {
    const { useSite } = await import('./use-site');
    await useSite().load();

    expect(useSite().state.brandColor).toBe('#10b981');
    expect(document.querySelector('link[rel="icon"]')?.getAttribute('href')).toBe('/nova.ico');
  });
});
