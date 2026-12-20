import { preferences, resetPreferences, updatePreferences } from '@vben/preferences';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { loadAccountPreferences, stopAccountPreferences } from '../account-preferences';

const mocks = vi.hoisted(() => ({
  appearance: undefined as string | undefined,
  brand: { value: null as null | { primaryColor: string } },
  changeLocale: vi.fn(async () => true),
  get: vi.fn(),
  loadBrand: vi.fn(async () => true),
  save: vi.fn(async () => undefined),
}));

vi.mock('@vben/locales', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@vben/locales')>()),
  changeLocale: mocks.changeLocale,
}));
vi.mock('#/api/core/preferences', () => ({
  getAccountPreferencesApi: mocks.get,
  updateAccountPreferencesApi: mocks.save,
}));
vi.mock('../use-tenant-brand', () => ({
  loadTenantBrand: mocks.loadBrand,
  tenantBrand: mocks.brand,
  tenantDefaultAppearance: () => mocks.appearance,
}));

const SAVE_DELAY_MS = 1000;

function accountHas(saved: null | Record<string, unknown>) {
  mocks.get.mockResolvedValue({ preferences: saved });
}

beforeEach(async () => {
  await resetPreferences();
  vi.useFakeTimers();
  vi.clearAllMocks();
  mocks.appearance = undefined;
  mocks.brand.value = null;
  mocks.loadBrand.mockResolvedValue(true);
});

afterEach(() => {
  stopAccountPreferences();
  vi.useRealTimers();
});

describe('account preferences', () => {
  it("replaces the previous user's settings with the account's and keeps what belongs to the browser", async () => {
    updatePreferences({
      app: { authPageLayout: 'panel-center', layout: 'header-nav' },
      sidebar: { collapsed: true },
      tabbar: { enable: false },
    });
    accountHas({
      app: { layout: 'mixed-nav' },
      theme: { mode: 'dark', radius: 9 },
      unknown: { x: 1 },
    });

    await loadAccountPreferences('nova');
    await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS * 2);

    expect(preferences.app.layout).toBe('mixed-nav');
    expect(preferences.theme.mode).toBe('dark');
    expect(preferences.tabbar.enable).toBe(true);
    expect(preferences.theme.radius).toBe('0.5');
    expect(preferences.app.authPageLayout).toBe('panel-center');
    expect(preferences.sidebar.collapsed).toBe(true);
    expect(mocks.save).not.toHaveBeenCalled();
  });

  it('saves only what differs from the defaults once the changes settle', async () => {
    accountHas(null);
    await loadAccountPreferences('nova');

    updatePreferences({ tabbar: { enable: false } });
    updatePreferences({ tabbar: { showIcon: false }, sidebar: { collapsed: true } });
    await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS - 1);
    expect(mocks.save).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);

    expect(mocks.save).toHaveBeenCalledTimes(1);
    expect(mocks.save).toHaveBeenCalledWith({ tabbar: { enable: false, showIcon: false } });
  });

  it('saves the chosen timezone to the account with the other preferences', async () => {
    accountHas(null);
    await loadAccountPreferences('nova');

    updatePreferences({ app: { timezone: 'Asia/Tokyo' } });
    await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS);

    expect(mocks.save).toHaveBeenCalledWith({ app: { timezone: 'Asia/Tokyo' } });
  });

  it("uses the tenant's default appearance until the account picks its own", async () => {
    mocks.appearance = 'dark';
    accountHas(null);
    await loadAccountPreferences('nova');
    expect(preferences.theme.mode).toBe('dark');

    updatePreferences({ theme: { mode: 'auto' } });
    await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS);

    expect(mocks.save).toHaveBeenCalledWith({ theme: { mode: 'auto' } });
  });

  it('leaves the theme color to the tenant brand when the tenant has one', async () => {
    mocks.brand.value = { primaryColor: '#123456' };
    accountHas({ theme: { colorPrimary: 'hsl(0 0% 0%)', builtinType: 'custom', radius: '1' } });
    await loadAccountPreferences('nova');

    updatePreferences({ theme: { colorPrimary: 'hsl(10 50% 50%)' } });
    await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS);

    expect(preferences.theme.colorPrimary).toBe('hsl(10 50% 50%)');
    expect(mocks.save).not.toHaveBeenCalled();
    expect(preferences.theme.radius).toBe('1');
  });

  it("switches to the account's language, or keeps the one picked before signing in", async () => {
    accountHas({ app: { locale: 'en-US' } });
    await loadAccountPreferences('nova');
    expect(mocks.changeLocale).toHaveBeenCalledWith('en-US');

    stopAccountPreferences();
    updatePreferences({ app: { locale: 'en-US' } });
    accountHas(null);
    await loadAccountPreferences('nova');
    await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS);

    expect(preferences.app.locale).toBe('en-US');
    expect(mocks.save).toHaveBeenCalledWith({ app: { locale: 'en-US' } });
  });

  it('never saves when the account or the brand could not be read, nor after logging out', async () => {
    mocks.get.mockRejectedValueOnce(new Error('offline'));
    await loadAccountPreferences('nova');
    updatePreferences({ tabbar: { enable: false } });
    await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS);

    mocks.loadBrand.mockResolvedValueOnce(false);
    accountHas(null);
    await loadAccountPreferences('nova');
    updatePreferences({ tabbar: { enable: true, showIcon: false } });
    await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS);

    accountHas(null);
    await loadAccountPreferences('nova');
    updatePreferences({ tabbar: { showMore: false } });
    stopAccountPreferences();
    await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS);

    expect(mocks.save).not.toHaveBeenCalled();
  });
});
