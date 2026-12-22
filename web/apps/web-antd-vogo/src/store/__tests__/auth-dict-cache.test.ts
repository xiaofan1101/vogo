import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  current: vi.fn(() => true),
  loginExpired: false,
  go: vi.fn(),
  reset: vi.fn(),
  setAccessCodes: vi.fn(),
  setUserInfo: vi.fn(),
  getAccessCodesApi: vi.fn(),
  getUserInfoApi: vi.fn(),
  invalidateDictOptions: vi.fn(),
  loginApi: vi.fn(),
  logoutApi: vi.fn(),
  acceptLogin: vi.fn(() => true),
}));

vi.mock('#/utils/browser-session', () => ({
  adminBrowser: {
    acceptLogin: mocks.acceptLogin,
    capture: () => mocks.current,
    end: vi.fn(),
    hint: 'session',
  },
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({
    currentRoute: { value: { fullPath: '/system/user', matched: [{}] } },
    go: mocks.go,
    push: vi.fn(),
    replace: vi.fn(),
  }),
}));
vi.mock('@vben/stores', () => ({
  resetAllStores: mocks.reset,
  useAccessStore: () => ({
    loginExpired: mocks.loginExpired,
    setAccessCodes: mocks.setAccessCodes,
    setLoginExpired: vi.fn(),
  }),
  useUserStore: () => ({ setUserInfo: mocks.setUserInfo }),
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
    mocks.loginExpired = false;
    setActivePinia(createPinia());
    vi.clearAllMocks();
  });

  it('discards the old account and rebuilds route permissions after modal sign-in', async () => {
    mocks.loginExpired = true;
    mocks.loginApi.mockResolvedValue({ mfaRequired: false });
    await useAuthStore().authLogin({ username: 'second-user' });
    expect(mocks.reset).toHaveBeenCalledOnce();
    expect(mocks.go).toHaveBeenCalledWith(0);
    expect(mocks.getAccessCodesApi).not.toHaveBeenCalled();
  });

  it('forgets the previous account’s dictionary options on logout', async () => {
    mocks.logoutApi.mockResolvedValue(undefined);

    await useAuthStore().logout();

    expect(mocks.invalidateDictOptions).toHaveBeenCalledOnce();
  });

  it('does not clear fresh permissions when a previous logout finishes late', async () => {
    mocks.logoutApi.mockRejectedValueOnce(new TypeError('network'));
    mocks.current.mockReturnValueOnce(false);
    await useAuthStore().logout();
    expect(mocks.reset).not.toHaveBeenCalled();
    expect(mocks.invalidateDictOptions).not.toHaveBeenCalled();
  });

  it('only publishes the profile and permission codes together for the same login', async () => {
    mocks.loginApi.mockResolvedValue({ mfaRequired: false });
    mocks.getUserInfoApi.mockResolvedValue({ homePath: '/workspace', realName: '' });
    mocks.getAccessCodesApi.mockResolvedValue(['old']);
    mocks.current.mockReturnValueOnce(false);
    const result = await useAuthStore().authLogin({});
    expect(result.userInfo).toBeNull();
    expect(mocks.setUserInfo).not.toHaveBeenCalled();
    expect(mocks.setAccessCodes).not.toHaveBeenCalled();
  });

  it('forgets cached dictionary options once the new browser session is established', async () => {
    mocks.loginApi.mockResolvedValue({ mfaRequired: false });
    mocks.getUserInfoApi.mockResolvedValue({ homePath: '/workspace', realName: '' });
    mocks.getAccessCodesApi.mockResolvedValue([]);

    await useAuthStore().authLogin({ password: 'secret', username: 'bob' });

    expect(mocks.invalidateDictOptions).toHaveBeenCalledOnce();
    // 先切换会话再清缓存：之后重新读取的字典选项属于新账号所在的租户。
    expect(mocks.acceptLogin.mock.invocationCallOrder[0]).toBeLessThan(
      mocks.invalidateDictOptions.mock.invocationCallOrder[0] ?? -1,
    );
  });
});
