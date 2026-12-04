import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  replace: vi.fn(),
  route: { path: '/system/config', query: {} as Record<string, string> },
  user: {
    userInfo: { homePath: '/analytics', mfaSetupRequired: false } as Record<string, unknown>,
    setUserInfo(info: Record<string, unknown>) {
      this.userInfo = info;
    },
  },
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({ currentRoute: { value: mocks.route }, replace: mocks.replace }),
}));
vi.mock('@vben/stores', () => ({
  resetAllStores: vi.fn(),
  useAccessStore: () => ({ setLoginExpired: vi.fn() }),
  useUserStore: () => mocks.user,
}));
vi.mock('@vben/preferences', () => ({ preferences: { app: {} } }));
vi.mock('ant-design-vue', () => ({ notification: { success: vi.fn(), warning: vi.fn() } }));
vi.mock('#/api', () => ({
  getAccessCodesApi: vi.fn(),
  getUserInfoApi: vi.fn(),
  loginApi: vi.fn(),
  logoutApi: vi.fn(),
}));
vi.mock('#/api/core/auth', () => ({
  identityCallbackLoginApi: vi.fn(),
  identityPasswordLoginApi: vi.fn(),
}));
vi.mock('#/composables/use-dict-options', () => ({ invalidateDictOptions: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/router', () => ({ resetRoutes: vi.fn() }));

const { useAuthStore } = await import('#/store/auth');

// 会话中途被要求绑定二次验证（例如刚在系统配置里打开「要求后台账号开启二次验证」）：
// 后端只放行绑定需要的接口，前端要转到绑定页，而不是在当前页面反复报错。
describe('requireMfaSetup', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.clearAllMocks();
    mocks.route = { path: '/system/config', query: {} };
    mocks.user.userInfo = { homePath: '/analytics', mfaSetupRequired: false };
  });

  it('marks the account and opens the binding page', async () => {
    await useAuthStore().requireMfaSetup();

    expect(mocks.user.userInfo.mfaSetupRequired).toBe(true);
    expect(mocks.replace).toHaveBeenCalledWith('/profile?tab=security&forceMfa=1');
  });

  it('stays on the binding page when it is already open', async () => {
    mocks.route = { path: '/profile', query: { forceMfa: '1', tab: 'security' } };

    await useAuthStore().requireMfaSetup();

    expect(mocks.replace).not.toHaveBeenCalled();
  });
});
