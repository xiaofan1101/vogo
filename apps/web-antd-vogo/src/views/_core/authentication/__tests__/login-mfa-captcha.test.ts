import type { PropType } from 'vue';

import { createApp, defineComponent, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import Login from '../login.vue';

interface SchemaField {
  componentProps?: Record<string, unknown>;
  fieldName: string;
}

const state = vi.hoisted(() => ({
  formValues: {} as Record<string, unknown>,
  setFieldValue: vi.fn(),
}));

const auth = vi.hoisted(() => ({
  authIdentityLogin: vi.fn(),
  authLogin: vi.fn(),
  authVerifyMfa: vi.fn(),
  loginLoading: false,
}));

const tenantConfig = vi.hoisted(() => ({
  value: { tenantId: 'default' } as Record<string, unknown>,
}));

const api = vi.hoisted(() => ({
  getCaptchaApi: vi.fn(async () => ({
    captchaId: 'captcha-1',
    image: 'data:image/png;base64,AAA',
  })),
}));

vi.mock('@vben/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/store', () => ({ useAuthStore: () => auth }));
vi.mock('#/api/core/auth', () => api);
vi.mock('#/api/core/tenant', () => ({
  getTenantPublicConfigApi: vi.fn(async () => tenantConfig.value),
}));
vi.mock('#/api/system/identity-source', () => ({
  authorizeIdentityApi: vi.fn(),
  getIdentityProvidersApi: vi.fn(async () => []),
}));
vi.mock('#/composables/use-tenant-brand', () => ({
  applyTenantBrand: vi.fn(),
}));
vi.mock('@vben/common-ui', async (importOriginal) => {
  const original = await importOriginal<typeof import('@vben/common-ui')>();
  // 只替换登录表单：按 schema 渲染字段名，提交时交出测试准备好的表单值。
  const AuthenticationLogin = defineComponent({
    props: { formSchema: { default: () => [], type: Array as PropType<SchemaField[]> } },
    emits: ['submit'],
    setup(props, { emit, expose }) {
      expose({ getFormApi: () => ({ setFieldValue: state.setFieldValue }) });
      return () =>
        h('div', { 'data-testid': 'login-form' }, [
          ...props.formSchema.map((field) => {
            const image = field.componentProps?.image;
            return h('span', {
              'data-field': field.fieldName,
              'data-image': typeof image === 'string' ? image : '',
            });
          }),
          h('button', {
            'data-testid': 'login-submit',
            onClick: () => emit('submit', { ...state.formValues }),
          }),
        ]);
    },
  });
  return { ...original, AuthenticationLogin };
});

let unmount: (() => void) | undefined;

afterEach(() => {
  unmount?.();
  unmount = undefined;
  document.body.replaceChildren();
  vi.clearAllMocks();
  state.formValues = {};
});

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
  unmount = () => app.unmount();
  await settle();
  return host;
}

function apiError(code: number) {
  return Object.assign(new Error(`code ${code}`), { response: { data: { code } } });
}

function click(host: HTMLElement, testId: string) {
  host.querySelector<HTMLElement>(`[data-testid="${testId}"]`)!.click();
}

function typeInto(host: HTMLElement, testId: string, value: string) {
  const input = host.querySelector<HTMLInputElement>(`[data-testid="${testId}"]`)!;
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
}

describe('login captcha and two-factor step', () => {
  // 租户把后台登录图形验证码设为「每次都要求」：登录页一打开就显示验证码，第一次提交就带上。
  it('shows the captcha up front when the tenant always requires it', async () => {
    tenantConfig.value = { loginCaptchaRequired: true, tenantId: 'default' };
    auth.authLogin.mockResolvedValueOnce({ userInfo: {} });
    try {
      const host = await mountLogin();
      expect(api.getCaptchaApi).toHaveBeenCalledTimes(1);
      expect(host.querySelector('[data-field="captchaAnswer"]')).not.toBeNull();

      state.formValues = { captchaAnswer: 'abcde', password: 'secret', username: 'admin' };
      click(host, 'login-submit');
      await settle();

      expect(auth.authLogin).toHaveBeenLastCalledWith(
        expect.objectContaining({ captchaAnswer: 'abcde', captchaId: 'captcha-1' }),
      );
    } finally {
      tenantConfig.value = { tenantId: 'default' };
    }
  });

  it('shows the captcha after the server asks for one and submits it with the next login', async () => {
    auth.authLogin.mockRejectedValueOnce(apiError(30_006)).mockResolvedValueOnce({ userInfo: {} });
    const host = await mountLogin();
    expect(host.querySelector('[data-field="captchaAnswer"]')).toBeNull();

    state.formValues = { password: 'secret', username: 'admin' };
    click(host, 'login-submit');
    await settle();

    expect(api.getCaptchaApi).toHaveBeenCalledTimes(1);
    const field = host.querySelector<HTMLElement>('[data-field="captchaAnswer"]');
    expect(field?.dataset.image).toBe('data:image/png;base64,AAA');
    expect(state.setFieldValue).toHaveBeenCalledWith('captchaAnswer', '');

    state.formValues = { captchaAnswer: ' AbCdE ', password: 'secret', username: 'admin' };
    click(host, 'login-submit');
    await settle();

    expect(auth.authLogin).toHaveBeenLastCalledWith(
      expect.objectContaining({
        captchaAnswer: 'AbCdE',
        captchaId: 'captcha-1',
        tenantId: 'default',
        username: 'admin',
      }),
    );
  });

  it('refreshes the captcha after every failed login once it is shown', async () => {
    auth.authLogin
      .mockRejectedValueOnce(apiError(30_006))
      .mockRejectedValueOnce(apiError(30_007))
      .mockRejectedValueOnce(apiError(30_001));
    const host = await mountLogin();
    for (let i = 0; i < 3; i += 1) {
      click(host, 'login-submit');
      await settle();
    }
    expect(api.getCaptchaApi).toHaveBeenCalledTimes(3);
  });

  it('asks for the second factor and goes back to the password when the ticket is no longer valid', async () => {
    auth.authLogin.mockResolvedValueOnce({ mfaTicket: 'ticket-1', userInfo: null });
    auth.authVerifyMfa
      .mockRejectedValueOnce(apiError(30_001))
      .mockRejectedValueOnce(apiError(30_008));
    const host = await mountLogin();

    state.formValues = { password: 'secret', username: 'admin' };
    click(host, 'login-submit');
    await settle();
    expect(host.querySelector('[data-testid="login-form"]')).toBeNull();
    expect(host.querySelector('[data-testid="login-mfa-step"]')).not.toBeNull();

    typeInto(host, 'mfa-code', '123456');
    await settle();
    click(host, 'mfa-submit');
    await settle();
    expect(auth.authVerifyMfa).toHaveBeenCalledWith({ code: '123456', ticket: 'ticket-1' });
    expect(host.querySelector<HTMLInputElement>('[data-testid="mfa-code"]')!.value).toBe('');

    typeInto(host, 'mfa-code', '654321');
    await settle();
    click(host, 'mfa-submit');
    await settle();
    expect(host.querySelector('[data-testid="login-mfa-step"]')).toBeNull();
    expect(host.querySelector('[data-testid="login-form"]')).not.toBeNull();
  });

  it('does not submit an empty second-factor code', async () => {
    auth.authLogin.mockResolvedValueOnce({ mfaTicket: 'ticket-2', userInfo: null });
    const host = await mountLogin();
    click(host, 'login-submit');
    await settle();

    click(host, 'mfa-submit');
    await settle();
    expect(auth.authVerifyMfa).not.toHaveBeenCalled();
  });
});
