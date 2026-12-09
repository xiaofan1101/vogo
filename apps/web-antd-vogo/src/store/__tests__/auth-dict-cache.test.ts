import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  getAccessCodesApi: vi.fn(),
  getUserInfoApi: vi.fn(),
  invalidateDictOptions: vi.fn(),
  loginApi: vi.fn(),
  logoutApi: vi.fn(),
  setAccessToken: vi.fn(),
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({
    currentRoute: { value: { fullPath: '/system/user' } },
    push: vi.fn(),
    replace: vi.fn(),
  }),
}));
vi.mock('@vben/stores', () => ({
  resetAllStores: vi.fn(),
  useAccessStore: () => ({
    loginExpired: false,
    setAccessCodes: vi.fn(),
    setAccessToken: mocks.setAccessToken,
    setLoginExpired: vi.fn(),
  }),
  useUserStore: () => ({ setUserInfo: vi.fn() }),
}));
vi.mock('@vben/preferences', () => ({ preferences: { app: { defaultHomePath: '/' } } }));
vi.mock('ant-design-vue', () => ({ notification: { success: vi.fn(), warning: vi.fn() } }));
vi.mock('#/api', () => ({
  getAccessCodesApi: mocks.getAccessCodesApi,
  getUserInfoApi: mocks.getUserInfoApi,
  loginApi: mocks.loginApi,
  logoutApi: mocks.logoutApi,
}));
vi.mock('#/api/core/auth', () => ({
  identityCallbackLoginApi: vi.fn(),
  identityPasswordLoginApi: vi.fn(),
}));
vi.mock('#/composables/use-dict-options', () => ({
  invalidateDictOptions: mocks.invalidateDictOptions,
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/router', () => ({ resetRoutes: vi.fn() }));

const { useAuthStore } = await import('#/store/auth');

describe('session caches', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.clearAllMocks();
  });

  it('forgets the previous account’s dictionary options on logout', async () => {
    mocks.logoutApi.mockResolvedValue(undefined);

    await useAuthStore().logout();

    expect(mocks.invalidateDictOptions).toHaveBeenCalledOnce();
  });

  it('forgets cached dictionary options once the new account’s token is set', async () => {
    mocks.loginApi.mockResolvedValue({ accessToken: 'token-b' });
    mocks.getUserInfoApi.mockResolvedValue({ homePath: '/workspace', realName: '' });
    mocks.getAccessCodesApi.mockResolvedValue([]);

    await useAuthStore().authLogin({ password: 'secret', username: 'bob' });

    expect(mocks.invalidateDictOptions).toHaveBeenCalledOnce();
    // 先换令牌再清缓存：之后重新读取的字典选项属于新账号所在的租户。
    expect(mocks.setAccessToken.mock.invocationCallOrder[0]).toBeLessThan(
      mocks.invalidateDictOptions.mock.invocationCallOrder[0] ?? -1,
    );
  });
});
