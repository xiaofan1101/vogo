import { globalSearchHistoryKey } from '@vben/constants';

import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  logoutApi: vi.fn(),
  replace: vi.fn(),
  resetAllStores: vi.fn(),
  resetRoutes: vi.fn(),
  warning: vi.fn(),
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({
    currentRoute: { value: { fullPath: '/system/user' } },
    replace: mocks.replace,
  }),
}));
vi.mock('@vben/stores', () => ({
  resetAllStores: mocks.resetAllStores,
  useAccessStore: () => ({ setLoginExpired: vi.fn() }),
  useUserStore: () => ({}),
}));
vi.mock('@vben/preferences', () => ({ preferences: { app: {} } }));
vi.mock('ant-design-vue', () => ({ notification: { success: vi.fn(), warning: mocks.warning } }));
vi.mock('#/api', () => ({
  getAccessCodesApi: vi.fn(),
  getUserInfoApi: vi.fn(),
  loginApi: vi.fn(),
  logoutApi: mocks.logoutApi,
}));
vi.mock('#/api/core/auth', () => ({
  identityCallbackLoginApi: vi.fn(),
  identityPasswordLoginApi: vi.fn(),
}));
vi.mock('#/composables/use-dict-options', () => ({ invalidateDictOptions: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/router', () => ({ resetRoutes: mocks.resetRoutes }));

const { useAuthStore } = await import('#/store/auth');

describe('logout', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.clearAllMocks();
  });

  it('revokes the server session before clearing the local login', async () => {
    mocks.logoutApi.mockResolvedValue(undefined);

    await useAuthStore().logout();

    expect(mocks.logoutApi.mock.invocationCallOrder[0]).toBeLessThan(
      mocks.resetAllStores.mock.invocationCallOrder[0] ?? -1,
    );
    expect(mocks.warning).not.toHaveBeenCalled();
    expect(mocks.replace).toHaveBeenCalledOnce();
  });

  it('drops the previous account routes and global search history', async () => {
    mocks.logoutApi.mockResolvedValue(undefined);
    localStorage.setItem(globalSearchHistoryKey(), JSON.stringify([{ path: '/system/user' }]));

    await useAuthStore().logout();

    expect(mocks.resetRoutes).toHaveBeenCalledOnce();
    expect(localStorage.getItem(globalSearchHistoryKey())).toBeNull();
  });

  it('still leaves this browser and warns when the server does not confirm the logout', async () => {
    mocks.logoutApi.mockRejectedValue(new Error('network down'));

    await useAuthStore().logout();

    expect(mocks.resetAllStores).toHaveBeenCalledOnce();
    expect(mocks.replace).toHaveBeenCalledOnce();
    expect(mocks.warning).toHaveBeenCalledWith(
      expect.objectContaining({ duration: 0, message: 'core.login.logoutUnconfirmed' }),
    );
  });
});
