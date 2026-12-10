import { iconifyApi, listIcons, loadIcon } from '@vben-core/icons';

import { describe, expect, it, vi } from 'vitest';

import { getOfflineIconNames, registerOfflineIconCollections } from './offline';

describe('offline iconify collections', () => {
  it('registers static iconify collections for runtime rendering', () => {
    registerOfflineIconCollections();

    expect(listIcons('', 'lucide')).toContain('lucide:settings');
    expect(listIcons('', 'ep')).toContain('ep:fold');
    expect(listIcons('', 'ant-design')).toContain('ant-design:upload-outlined');
    expect(listIcons('', 'ion')).toContain('ion:logo-vue');
    expect(listIcons('', 'carbon')).toContain('carbon:workspace');
  });

  it('lists local icon names for icon picker search', () => {
    expect(getOfflineIconNames('lucide')).toContain('lucide:settings');
    expect(getOfflineIconNames('ant-design')).toContain(
      'ant-design:upload-outlined',
    );
  });

  it('does not fall back to Iconify API for missing icons in bundled collections', async () => {
    const fetchMock = vi.fn(() => Promise.reject(new Error('network blocked')));
    vi.stubGlobal('fetch', fetchMock);
    registerOfflineIconCollections();

    await expect(loadIcon('lucide:not-a-local-icon')).rejects.toBeTruthy();

    expect(fetchMock).not.toHaveBeenCalled();
    vi.unstubAllGlobals();
  });

  it('never requests icons from the Iconify online API, even for collections that are not bundled', async () => {
    registerOfflineIconCollections();

    const remoteFetch = iconifyApi.getFetch();

    expect(remoteFetch).toBeTypeOf('function');
    await expect(
      remoteFetch!('https://api.iconify.design/tabler.json?icons=home'),
    ).rejects.toThrow(/离线图标/);
    await expect(loadIcon('tabler:home')).rejects.toBeTruthy();
  });
});
