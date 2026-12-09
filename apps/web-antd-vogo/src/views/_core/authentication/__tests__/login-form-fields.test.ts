import { createApp, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import Login from '../login.vue';

const auth = vi.hoisted(() => ({
  authIdentityLogin: vi.fn(),
  authLogin: vi.fn(),
  authVerifyMfa: vi.fn(),
  loginLoading: false,
}));
const tenant = vi.hoisted(() => ({
  applyBrand: vi.fn(),
  config: {} as Record<string, unknown>,
  providers: [] as { id: string; kind: string; name: string }[],
  push: vi.fn(),
}));

vi.mock('@vben/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-router')>()),
  useRouter: () => ({ push: tenant.push }),
}));
vi.mock('#/store', () => ({ useAuthStore: () => auth }));
vi.mock('#/api/core/auth', () => ({ getCaptchaApi: vi.fn() }));
vi.mock('#/api/core/tenant', () => ({
  getTenantPublicConfigApi: vi.fn(async () => tenant.config),
}));
vi.mock('#/api/system/identity-source', () => ({
  authorizeIdentityApi: vi.fn(),
  getIdentityProvidersApi: vi.fn(async () => tenant.providers),
}));
vi.mock('#/composables/use-tenant-brand', () => ({ applyTenantBrand: tenant.applyBrand }));

const REMEMBER_KEY = `REMEMBER_ME_USERNAME_${location.hostname}`;
const cleanup: (() => void)[] = [];

async function settle() {
  for (let i = 0; i < 10; i += 1) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountLogin() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(Login);
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await settle();
  return host;
}

function unmountAll() {
  cleanup.splice(0).forEach((dispose) => dispose());
}

function input(host: HTMLElement, name: string) {
  return host.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
}

async function typeInto(element: HTMLInputElement, value: string) {
  element.value = value;
  element.dispatchEvent(new Event('input', { bubbles: true }));
  await settle();
}

function rememberCheckbox(host: HTMLElement) {
  return host.querySelector<HTMLElement>('[aria-label="authentication.rememberMe"]');
}

async function submit(host: HTMLElement) {
  host.querySelector<HTMLButtonElement>('button[aria-label="login"]')!.click();
  await settle();
}

beforeEach(() => {
  tenant.config = { rememberAccountEnabled: true, systemName: 'Acme Admin', tenantId: 'acme' };
  tenant.providers = [];
  auth.authLogin.mockResolvedValue({ userInfo: {} });
  localStorage.clear();
});

afterEach(() => {
  unmountAll();
  document.body.innerHTML = '';
  localStorage.clear();
  vi.clearAllMocks();
});

describe('login form field guidance', () => {
  it('signs in to the tenant resolved from the domain with only account and password', async () => {
    const host = await mountLogin();

    expect(tenant.applyBrand).toHaveBeenCalledWith(tenant.config);
    expect(host.textContent).toContain('Acme Admin');
    expect(input(host, 'username').placeholder).toBe('core.login.accountPlaceholder');
    expect(input(host, 'password').placeholder).toBe('core.login.passwordPlaceholder');
    expect(input(host, 'password').type).toBe('password');
    expect(host.textContent).toContain('authentication.forgetPassword');
    // 手机号、扫码、注册、第三方登录都没有接后端，不显示入口。
    for (const hidden of [
      'authentication.mobileLogin',
      'authentication.qrcodeLogin',
      'authentication.createAccount',
      'authentication.thirdPartyLogin',
    ]) {
      expect(host.textContent).not.toContain(hidden);
    }

    await typeInto(input(host, 'username'), 'alice');
    await typeInto(input(host, 'password'), 'S3cret!');
    await submit(host);

    expect(auth.authLogin).toHaveBeenCalledWith(
      expect.objectContaining({ password: 'S3cret!', tenantId: 'acme', username: 'alice' }),
    );
  });

  it('hides the remember-account switch when the tenant turns it off', async () => {
    tenant.config = { rememberAccountEnabled: false, tenantId: 'acme' };
    const host = await mountLogin();

    expect(rememberCheckbox(host)).toBeNull();
  });

  it('hides forget-password for a directory login method', async () => {
    tenant.providers = [{ id: 'corp-ldap', kind: 'ldap', name: 'Corp LDAP' }];
    const host = await mountLogin();
    expect(host.textContent).toContain('authentication.forgetPassword');

    host
      .querySelector<HTMLElement>('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await settle();
    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((option) => option.textContent?.trim() === 'Corp LDAP')!
      .click();
    await settle();

    expect(input(host, 'username')).not.toBeNull();
    expect(host.textContent).not.toContain('authentication.forgetPassword');
  });

  // 记住账号只记账号：密码不写进浏览器存储，下次打开登录页只回填账号。
  it('remembers only the account and never persists the password', async () => {
    let host = await mountLogin();
    const remember = rememberCheckbox(host)!;
    expect(remember).not.toBeNull();
    remember.click();
    await settle();
    await typeInto(input(host, 'username'), 'alice');
    await typeInto(input(host, 'password'), 'S3cret!');
    await submit(host);

    expect(auth.authLogin).toHaveBeenCalled();
    expect(localStorage.getItem(REMEMBER_KEY)).toBe('alice');
    const stored = Object.keys(localStorage).map((key) => localStorage.getItem(key) ?? '');
    expect(stored.some((value) => value.includes('S3cret!'))).toBe(false);

    unmountAll();
    host = await mountLogin();

    expect(input(host, 'username').value).toBe('alice');
    expect(input(host, 'password').value).toBe('');
  });
});
