import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { describe, expect, it, vi } from 'vitest';

vi.mock('../api', () => ({
  getDocumentTreeApi: async () => ({ categories: [], documents: [] }),
  getHomeDataApi: async () => ({
    articles: [],
    blocks: [],
    page: { id: '', seoDescription: '', seoTitle: '' },
    site: { brandColor: '', name: 'Nova 教育', systemName: 'Nova 教育', template: 'clean' },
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
});
