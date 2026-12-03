import { beforeEach, describe, expect, it, vi } from 'vitest';

import { applyTenantBrand, BUILT_IN_SYSTEM_NAME } from '../use-tenant-brand';

const preferences = vi.hoisted(() => ({
  current: { theme: { colorPrimary: 'hsl(212 100% 45%)' } },
  initial: {
    app: { name: 'Vogo' },
    logo: { source: '/built-in-logo.webp', sourceDark: undefined },
    theme: { builtinType: 'default', colorPrimary: 'hsl(212 100% 45%)' },
  },
  update: vi.fn(),
}));

vi.mock('@vben/preferences', () => ({
  get preferences() {
    return preferences.current;
  },
  preferencesManager: { getInitialPreferences: () => preferences.initial },
  updatePreferences: preferences.update,
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/core/tenant', () => ({ getTenantPublicConfigApi: vi.fn() }));

const base = {
  adminEntryEnabled: true,
  copyrightOwner: '',
  defaultAppearance: 'auto',
  defaultHomePath: '/analytics',
  domain: '',
  favicon: '',
  icp: '',
  loginImage: '',
  loginSlogan: '',
  logo: '',
  logoDark: '',
  maintenanceEnabled: false,
  maintenanceMessage: '',
  name: 'Nova',
  primaryColor: '',
  rememberAccountEnabled: true,
  systemName: BUILT_IN_SYSTEM_NAME,
  tenantId: 'nova',
};

function favicon() {
  return document.querySelector<HTMLLinkElement>('link[rel="icon"]')!.getAttribute('href');
}

function brandUpdates() {
  return preferences.update.mock.calls.map(([update]) => update).filter((update) => update.app);
}

function appearanceUpdates() {
  return preferences.update.mock.calls
    .map(([update]) => update)
    .filter((update) => update.theme?.mode)
    .map((update) => update.theme.mode);
}

beforeEach(() => {
  preferences.current.theme.colorPrimary = preferences.initial.theme.colorPrimary;
  preferences.update.mockReset();
  preferences.update.mockImplementation((update) => {
    if (update.theme?.colorPrimary)
      preferences.current.theme.colorPrimary = update.theme.colorPrimary;
  });
  localStorage.clear();
  document.head.innerHTML = '<link rel="icon" href="/favicon.ico" />';
});

describe('tenant brand', () => {
  it('applies the tenant name, logos, brand color and tab icon', () => {
    applyTenantBrand({
      ...base,
      copyrightOwner: 'Nova 教育科技有限公司',
      favicon: '/nova.ico',
      icp: '京ICP备1号',
      logo: 'https://nova.example.com/logo.png',
      primaryColor: '#10b981',
      systemName: 'Nova 教育',
    });
    expect(brandUpdates().at(-1)).toEqual({
      app: { name: 'Nova 教育' },
      copyright: {
        companyName: 'Nova 教育科技有限公司',
        companySiteLink: '',
        date: String(new Date().getFullYear()),
        enable: true,
        icp: '京ICP备1号',
        icpLink: 'https://beian.miit.gov.cn/',
      },
      logo: {
        source: 'https://nova.example.com/logo.png',
        sourceDark: 'https://nova.example.com/logo.png',
      },
      theme: { builtinType: 'custom', colorPrimary: '#10b981' },
    });
    expect(favicon()).toBe('/nova.ico');
  });

  it('restores the built-in brand for anything the tenant has not set', () => {
    applyTenantBrand({ ...base, favicon: '/nova.ico', primaryColor: '#10b981' });
    applyTenantBrand(base);
    expect(brandUpdates().at(-1)).toEqual({
      app: { name: 'core.login.defaultSystemName' },
      copyright: {
        companyName: 'core.login.defaultSystemName',
        companySiteLink: '',
        date: String(new Date().getFullYear()),
        enable: true,
        icp: '',
        icpLink: '',
      },
      logo: { source: '/built-in-logo.webp', sourceDark: '/built-in-logo.webp' },
      theme: { builtinType: 'default', colorPrimary: 'hsl(212 100% 45%)' },
    });
    expect(favicon()).toBe('/favicon.ico');
  });

  it('keeps the color a user picked when the tenant has no brand color', () => {
    preferences.current.theme.colorPrimary = '#7c3aed';
    applyTenantBrand(base);
    expect(brandUpdates().at(-1)).not.toHaveProperty('theme');
  });

  it('leaves the appearance to the account preferences after login', () => {
    applyTenantBrand({ ...base, defaultAppearance: 'dark', tenantId: 'after-login' }, false);
    expect(appearanceUpdates()).toEqual([]);
  });

  it('applies a default appearance once, then leaves the choice to the user', () => {
    applyTenantBrand({ ...base, defaultAppearance: 'dark' });
    applyTenantBrand({ ...base, defaultAppearance: 'dark' });
    expect(appearanceUpdates()).toEqual(['dark']);
    applyTenantBrand({ ...base, defaultAppearance: 'light' });
    expect(appearanceUpdates()).toEqual(['dark', 'light']);
  });
});
