import { afterEach, describe, expect, it, vi } from 'vitest';

import { fetchIconsData, ICONS_MAP } from './icons';

describe('fetchIconsData', () => {
  afterEach(() => {
    delete ICONS_MAP.lucide;
    delete ICONS_MAP['unknown-prefix'];
    vi.unstubAllGlobals();
  });

  it('loads icon names from local iconify collections without network access', async () => {
    const fetchMock = vi.fn(() => Promise.reject(new Error('network blocked')));
    vi.stubGlobal('fetch', fetchMock);

    const icons = await fetchIconsData('lucide');

    expect(fetchMock).not.toHaveBeenCalled();
    expect(icons).toContain('lucide:settings');
    expect(icons).toContain('lucide:database');
  });

  it('returns an empty list for unsupported collections without falling back to network', async () => {
    const fetchMock = vi.fn(() => Promise.reject(new Error('network blocked')));
    vi.stubGlobal('fetch', fetchMock);

    const icons = await fetchIconsData('unknown-prefix');

    expect(fetchMock).not.toHaveBeenCalled();
    expect(icons).toEqual([]);
  });
});
