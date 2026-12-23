import { createApp, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import ForgetPassword from '../forget-password.vue';

const api = vi.hoisted(() => ({
  captcha: vi.fn(),
  options: vi.fn(),
  replace: vi.fn(),
  reset: vi.fn(),
  send: vi.fn(),
  tenant: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn(), replace: api.replace }) }));
vi.mock('#/api/core/tenant', () => ({ getTenantPublicConfigApi: api.tenant }));
vi.mock('#/api/core/auth', () => ({
  getCaptchaApi: api.captcha,
  getPasswordResetOptionsApi: api.options,
  resetPasswordByCodeApi: api.reset,
  sendPasswordResetCodeApi: api.send,
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(ForgetPassword);
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function field(name: string) {
  const element = document.querySelector<HTMLInputElement>(
    `[data-test="${name}"], [data-testid="${name}"]`,
  );
  if (!element) throw new Error(`missing ${name}`);
  return element.tagName === 'INPUT' ? element : element.querySelector('input')!;
}

async function type(name: string, value: string) {
  const input = field(name);
  input.value = value;
  input.dispatchEvent(new Event('input'));
  await flush();
}

function button(name: string) {
  return document.querySelector<HTMLButtonElement>(`[data-test="${name}"]`)!;
}

let captchaCount = 0;
beforeEach(() => {
  captchaCount = 0;
  api.captcha.mockImplementation(async () => {
    captchaCount += 1;
    return { captchaId: `c-${captchaCount}`, image: `data:image/png;base64,${captchaCount}` };
  });
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('admin forget password page', () => {
  it('uses an invitation without issuing a new recovery code', async () => {
    api.tenant.mockResolvedValue({ tenantId: 't_site' });
    api.options.mockResolvedValue({ email: true, sms: true });
    api.reset.mockResolvedValue(undefined);
    await mountPage();
    await type('reset-username', 'alice');
    document.querySelector<HTMLInputElement>('input[value="invitation"]')!.click();
    await flush();
    expect(button('reset-send')).toBeNull();
    await type('reset-code', '351604');
    await type('reset-password', 'New-Pass-7395!');
    await type('reset-confirm', 'New-Pass-7395!');
    button('reset-submit').click();
    await flush();
    expect(api.send).not.toHaveBeenCalled();
    expect(api.reset).toHaveBeenCalledWith({
      invitation: true,
      tenantId: 't_site',
      code: '351604',
      username: 'alice',
      newPassword: 'New-Pass-7395!',
    });
  });
  it('tells the user when the site has no reset channel and cannot send codes', async () => {
    api.tenant.mockResolvedValue({ tenantId: 't_site' });
    api.options.mockResolvedValue({ email: false, sms: false });
    await mountPage();

    expect(api.options).toHaveBeenCalledWith('t_site');
    expect(document.querySelector('[data-test="reset-unavailable"]')).not.toBeNull();
    expect(button('reset-send').disabled).toBe(true);
  });

  it('sends a code for the detected tenant, then resets with the code and new password', async () => {
    api.tenant.mockResolvedValue({ tenantId: 't_site' });
    api.options.mockResolvedValue({ email: false, sms: true });
    api.send.mockResolvedValue({ message: 'sent', retryAfterSeconds: 60 });
    api.reset.mockResolvedValue(undefined);
    await mountPage();

    await type('reset-username', ' alice ');
    expect(button('reset-send').disabled).toBe(true);
    await type('captcha-answer', ' abcde ');
    button('reset-send').click();
    await flush();
    expect(api.send).toHaveBeenCalledWith({
      captchaAnswer: 'abcde',
      captchaId: 'c-1',
      channel: 'sms',
      tenantId: 't_site',
      username: 'alice',
    });
    expect(document.querySelector('[data-test="reset-sent"]')?.textContent).toContain(
      'core.forgetPassword.sent',
    );
    expect(button('reset-send').disabled).toBe(true);
    // 倒计时中不能再发送，也不显示图形验证码。
    expect(document.querySelector('[data-test="reset-captcha"]')).toBeNull();

    await type('reset-code', '123456');
    await type('reset-password', 'New-Pass-7395!');
    await type('reset-confirm', 'Other-Pass-1!');
    expect(button('reset-submit').disabled).toBe(true);
    await type('reset-confirm', 'New-Pass-7395!');
    button('reset-submit').click();
    await flush();

    expect(api.reset).toHaveBeenCalledWith({
      code: '123456',
      newPassword: 'New-Pass-7395!',
      tenantId: 't_site',
      username: 'alice',
    });
    expect(api.replace).toHaveBeenCalledWith('/auth/login');
  });

  // 租户停用或查询失败时不能改用平台租户找回密码。
  it('is unavailable when the tenant cannot be detected', async () => {
    api.tenant.mockRejectedValue(new Error('tenant disabled'));
    await mountPage();
    expect(api.options).not.toHaveBeenCalled();
    expect(document.querySelector('[data-test="reset-unavailable"]')).not.toBeNull();
  });

  it('keeps the form when sending is throttled', async () => {
    api.tenant.mockResolvedValue({ tenantId: 't_site' });
    api.options.mockResolvedValue({ email: true, sms: false });
    api.send.mockRejectedValue(new Error('操作过于频繁，请稍后再试'));
    await mountPage();

    expect(api.options).toHaveBeenCalledWith('t_site');
    await type('reset-username', 'bob');
    await type('captcha-answer', 'abcde');
    button('reset-send').click();
    await flush();
    expect(api.send).toHaveBeenCalledWith({
      captchaAnswer: 'abcde',
      captchaId: 'c-1',
      channel: 'email',
      tenantId: 't_site',
      username: 'bob',
    });
    expect(document.querySelector('[data-test="reset-code"]')).toBeNull();
    // 提交过的图形验证码已作废：换一张新图、清空答案，填好后才能再发送。
    expect(api.captcha).toHaveBeenCalledTimes(2);
    expect(document.querySelector('[data-test="reset-captcha"] img')?.getAttribute('src')).toBe(
      'data:image/png;base64,2',
    );
    expect(field('captcha-answer').value).toBe('');
    expect(button('reset-send').disabled).toBe(true);
    await type('captcha-answer', 'fghij');
    expect(button('reset-send').disabled).toBe(false);
  });
});
