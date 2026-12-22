import { createApp, defineComponent, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import AccountSetup from '../authentication/account-setup.vue';

const mocks = vi.hoisted(() => {
  const userInfo: Record<string, unknown> = {};
  return {
    access: { browserSession: 'token' },
    auth: {
      authLogin: vi.fn(),
      fetchUserInfo: vi.fn(),
      logout: vi.fn(),
      pending: 'Initial-Pass-1!',
      takePendingPassword: vi.fn(),
    },
    changePassword: vi.fn(),
    info: vi.fn(),
    replace: vi.fn(),
    route: { path: '/auth/account-setup' },
    success: vi.fn(),
    user: {
      userInfo,
      setUserInfo(info: Record<string, unknown>) {
        this.userInfo = info;
      },
    },
    warning: vi.fn(),
  };
});

vi.mock('vue-router', () => ({
  useRouter: () => ({ currentRoute: { value: mocks.route }, replace: mocks.replace }),
}));
vi.mock('@vben/stores', () => ({
  useAccessStore: () => mocks.access,
  useUserStore: () => mocks.user,
}));
vi.mock('@vben/preferences', () => ({ preferences: { app: { defaultHomePath: '/analytics' } } }));
vi.mock('#/store', () => ({ useAuthStore: () => mocks.auth }));
vi.mock('#/api/system/user', () => ({ changeCurrentUserPasswordApi: mocks.changePassword }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('ant-design-vue', async (importOriginal) => {
  const original = await importOriginal<typeof import('ant-design-vue')>();
  return {
    ...original,
    message: { info: mocks.info, warning: mocks.warning },
    notification: { success: mocks.success },
  };
});
// 绑定验证器的流程由个人中心的组件测试覆盖，这里用替身：两个按钮分别表示确认绑定和看完恢复码。
vi.mock('../profile/mfa-setup-flow.vue', () => ({
  default: defineComponent({
    emits: ['done', 'enabled'],
    setup(_, { emit }) {
      return () =>
        h('div', { 'data-test': 'mfa-flow' }, [
          h('button', { 'data-test': 'mfa-flow-enabled', onClick: () => emit('enabled') }),
          h('button', { 'data-test': 'mfa-flow-done', onClick: () => emit('done') }),
        ]);
    },
  }),
}));

let unmount: (() => void) | undefined;

beforeEach(() => {
  mocks.access.browserSession = 'token';
  mocks.auth.pending = 'Initial-Pass-1!';
  mocks.auth.takePendingPassword.mockImplementation(() => {
    const password = mocks.auth.pending;
    mocks.auth.pending = '';
    return password;
  });
  mocks.auth.fetchUserInfo.mockImplementation(async () => mocks.user.userInfo);
  mocks.changePassword.mockResolvedValue(undefined);
  mocks.user.userInfo = {
    homePath: '/workspace',
    mustChangePassword: true,
    tenantId: 'default',
    username: 'admin',
  };
});

afterEach(() => {
  unmount?.();
  unmount = undefined;
  document.body.replaceChildren();
  vi.clearAllMocks();
});

async function settle() {
  for (let i = 0; i < 10; i += 1) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountSetup() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(AccountSetup);
  app.use(Antd);
  app.mount(host);
  unmount = () => app.unmount();
  await settle();
  return host;
}

function field(host: HTMLElement, name: string) {
  const element = host.querySelector<HTMLElement>(`[data-test="${name}"]`);
  if (!element) return null;
  return element.tagName === 'INPUT'
    ? (element as HTMLInputElement)
    : element.querySelector('input');
}

function typeInto(host: HTMLElement, name: string, value: string) {
  const input = field(host, name)!;
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
}

function click(host: HTMLElement, name: string) {
  host.querySelector<HTMLElement>(`[data-test="${name}"]`)!.click();
}

// 首次登录要修改初始密码时留在登录页的布局里改：刚输入的登录密码直接当作当前密码，改完用新密码自动重新登录，
// 提示以后在哪里修改并进入首页。
describe('account setup after the first sign-in', () => {
  it('explains an administrator request independently of the initial password rule', async () => {
    mocks.user.userInfo.sessionPasswordChangeRequested = true;
    const host = await mountSetup();
    expect(host.textContent).toContain('core.accountSetup.passwordRequestedTitle');
    expect(host.querySelector('[data-test="setup-password-notice"]')?.textContent).toContain(
      'core.accountSetup.passwordRequestedDesc',
    );
    expect(host.textContent).not.toContain('core.accountSetup.passwordDesc');
    expect(field(host, 'setup-new-password')).not.toBeNull();
  });

  it('changes the initial password, signs in again and goes home with a hint', async () => {
    mocks.auth.authLogin.mockImplementation(
      async (_params: unknown, onSuccess: () => Promise<void>) => {
        mocks.user.userInfo = { ...mocks.user.userInfo, mustChangePassword: false };
        await onSuccess();
        return { userInfo: mocks.user.userInfo };
      },
    );
    const host = await mountSetup();
    expect(host.querySelector('[data-test="setup-password-notice"]')).not.toBeNull();
    expect(field(host, 'setup-current-password')).toBeNull();

    typeInto(host, 'setup-new-password', 'My-New-Pass-2!');
    typeInto(host, 'setup-confirm-password', 'My-New-Pass-2!');
    await settle();
    click(host, 'setup-submit-password');
    await settle();

    expect(mocks.changePassword).toHaveBeenCalledWith({
      newPassword: 'My-New-Pass-2!',
      oldPassword: 'Initial-Pass-1!',
    });
    expect(mocks.auth.authLogin).toHaveBeenCalledWith(
      { password: 'My-New-Pass-2!', tenantId: 'default', username: 'admin' },
      expect.any(Function),
    );
    expect(mocks.success).toHaveBeenCalledWith(
      expect.objectContaining({ description: 'core.accountSetup.doneDesc' }),
    );
    expect(mocks.replace).toHaveBeenCalledWith('/workspace');
  });

  it('binds two-factor verification right after the password when the tenant requires it', async () => {
    mocks.auth.authLogin.mockImplementation(async () => {
      mocks.user.userInfo = {
        ...mocks.user.userInfo,
        mfaSetupRequired: true,
        mustChangePassword: false,
      };
      return { userInfo: mocks.user.userInfo };
    });
    const host = await mountSetup();
    typeInto(host, 'setup-new-password', 'My-New-Pass-2!');
    typeInto(host, 'setup-confirm-password', 'My-New-Pass-2!');
    await settle();
    click(host, 'setup-submit-password');
    await settle();

    expect(host.querySelector('[data-test="setup-mfa-notice"]')).not.toBeNull();
    click(host, 'mfa-flow-enabled');
    await settle();
    expect(mocks.user.userInfo.mfaSetupRequired).toBe(false);
    click(host, 'mfa-flow-done');
    await settle();
    expect(mocks.success).toHaveBeenCalledWith(
      expect.objectContaining({ description: 'core.accountSetup.doneWithMfaDesc' }),
    );
    expect(mocks.replace).toHaveBeenCalledWith('/workspace');
  });

  it('asks for the current password after a page reload and checks the confirmation', async () => {
    mocks.auth.pending = '';
    const host = await mountSetup();
    expect(field(host, 'setup-current-password')).not.toBeNull();

    typeInto(host, 'setup-current-password', 'Initial-Pass-1!');
    typeInto(host, 'setup-new-password', 'My-New-Pass-2!');
    typeInto(host, 'setup-confirm-password', 'Other-Pass-3!');
    await settle();
    click(host, 'setup-submit-password');
    await settle();
    expect(mocks.warning).toHaveBeenCalledWith('core.accountSetup.passwordMismatch');
    expect(mocks.changePassword).not.toHaveBeenCalled();
  });

  it('goes straight to binding when only two-factor verification is required', async () => {
    mocks.user.userInfo = {
      homePath: '/workspace',
      mfaSetupRequired: true,
      tenantId: 'default',
      username: 'admin',
    };
    const host = await mountSetup();
    expect(host.querySelector('[data-test="mfa-flow"]')).not.toBeNull();
    expect(host.querySelector('[data-test="setup-password-notice"]')).toBeNull();
  });
});
