import type { PasswordForgotOptions } from '../api';

import { createApp, h, nextTick } from 'vue';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../api';
import { authCopy, authError } from '../auth-copy';
import MemberPasswordForgot from './MemberPasswordForgot.vue';

/** 接口返回的会员认证报错：提示是服务端翻译好的文字，编码在 reason 里。 */
function serverError(code: string) {
  return new ApiError(`server:${code}`, 400, 20_002, `member_auth.${code}`);
}

const api = vi.hoisted(() => ({ captcha: vi.fn(), reset: vi.fn(), send: vi.fn() }));
vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  getCaptchaApi: api.captcha,
  resetForgottenPasswordApi: api.reset,
  sendPasswordForgotCodeApi: api.send,
}));

const cleanup: (() => void)[] = [];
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
  vi.clearAllMocks();
});

async function flush() {
  for (let n = 0; n < 5; n += 1) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountForgot(options: PasswordForgotOptions) {
  const onReset = vi.fn();
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () => h(MemberPasswordForgot, { allowedPrefixes: ['+86'], onReset, options }),
  });
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  host.querySelector<HTMLButtonElement>('.forgot-entry')!.click();
  await flush();
  return { host, onReset };
}

async function type(input: HTMLInputElement, value: string) {
  input.value = value;
  input.dispatchEvent(new Event('input'));
  await flush();
}

function captchaInput(host: HTMLElement) {
  return host.querySelector<HTMLInputElement>('.captcha-row input')!;
}

describe('member forgot password', () => {
  it('activates with the received invitation without replacing it with a reset code', async () => {
    api.reset.mockResolvedValue({});
    const { host, onReset } = await mountForgot({ email: true, sms: true });
    host.querySelector<HTMLInputElement>('input[value="invitation"]')!.click();
    await flush();
    await type(host.querySelector<HTMLInputElement>('input[autocomplete="username"]')!, 'alice');
    const [code, password, confirm] = host.querySelectorAll<HTMLInputElement>('form input');
    await type(code, '120800');
    await type(password, 'New-Sample-2026');
    await type(confirm, 'New-Sample-2026');
    host.querySelector('form')!.dispatchEvent(new Event('submit'));
    await flush();
    expect(api.send).not.toHaveBeenCalled();
    expect(api.reset).toHaveBeenCalledWith({
      channel: 'email',
      username: 'alice',
      invitation: true,
      code: '120800',
      newPassword: 'New-Sample-2026',
    });
    expect(onReset).toHaveBeenCalledOnce();
  });
  it('sends a code to the phone, then resets with the same phone, code and new password', async () => {
    api.send.mockResolvedValue({ message: 'sent', retryAfterSeconds: 60 });
    api.reset.mockResolvedValue({});
    const { host, onReset } = await mountForgot({ email: true, sms: true });

    expect(host.querySelectorAll('input[name="forgot-channel"]')).toHaveLength(2);
    await type(host.querySelector<HTMLInputElement>('input[type="tel"]')!, ' +86 13800000000 ');
    // 没填图形验证码不能发送。
    expect(host.querySelector<HTMLButtonElement>('.forgot-send')!.disabled).toBe(true);
    await type(captchaInput(host), ' abcde ');
    host.querySelector<HTMLButtonElement>('.forgot-send')!.click();
    await flush();

    expect(api.send).toHaveBeenCalledWith({
      captchaAnswer: 'abcde',
      captchaId: 'c-1',
      channel: 'sms',
      phone: '+86 13800000000',
    });
    expect(host.textContent).toContain(authCopy.forgotSent);
    expect(host.querySelector<HTMLButtonElement>('.forgot-send')!.disabled).toBe(true);
    expect(host.querySelector<HTMLInputElement>('input[type="tel"]')!.disabled).toBe(true);
    // 倒计时中不能再发送，也不显示图形验证码。
    expect(host.querySelector('.captcha-row')).toBeNull();

    const [code, password, confirm] = host.querySelectorAll<HTMLInputElement>('form input');
    await type(code, '123456');
    await type(password, 'New-Pass-7395!');
    await type(confirm, 'Other-Pass-1!');
    expect(host.textContent).toContain(authCopy.passwordMismatch);
    expect(host.querySelector<HTMLButtonElement>('.forgot-submit')!.disabled).toBe(true);
    await type(confirm, 'New-Pass-7395!');
    host.querySelector('form')!.dispatchEvent(new Event('submit'));
    await flush();

    expect(api.reset).toHaveBeenCalledWith({
      channel: 'sms',
      code: '123456',
      newPassword: 'New-Pass-7395!',
      phone: '+86 13800000000',
    });
    expect(onReset).toHaveBeenCalledTimes(1);
    expect(host.querySelector('form')).toBeNull();
    expect(host.querySelector('.forgot-entry')).not.toBeNull();
  });

  it('uses the member account for email and shows throttling and wrong-code errors', async () => {
    api.send
      .mockRejectedValueOnce(serverError('auth_rate_limited'))
      .mockResolvedValueOnce({ message: 'sent', retryAfterSeconds: 0 });
    api.reset.mockRejectedValue(serverError('password_reset_code_invalid'));
    const { host, onReset } = await mountForgot({ email: true, sms: false });

    expect(host.querySelector('input[name="forgot-channel"]')).toBeNull();
    expect(host.querySelector('input[type="tel"]')).toBeNull();
    await type(host.querySelector<HTMLInputElement>('input[autocomplete="username"]')!, 'alice');
    await type(captchaInput(host), 'abcde');
    host.querySelector<HTMLButtonElement>('.forgot-send')!.click();
    await flush();
    expect(host.querySelector('[role="alert"]')!.textContent).toBe(
      authError(serverError('auth_rate_limited')),
    );
    expect(host.querySelector('form')).toBeNull();
    // 提交过的图形验证码已作废：换一张新图、清空答案，填好后才能再发送。
    expect(api.captcha).toHaveBeenCalledTimes(2);
    expect(host.querySelector('.captcha-image img')!.getAttribute('src')).toBe(
      'data:image/png;base64,2',
    );
    expect(captchaInput(host).value).toBe('');
    expect(host.querySelector<HTMLButtonElement>('.forgot-send')!.disabled).toBe(true);

    await type(captchaInput(host), 'fghij');
    host.querySelector<HTMLButtonElement>('.forgot-send')!.click();
    await flush();
    expect(api.send).toHaveBeenLastCalledWith({
      captchaAnswer: 'fghij',
      captchaId: 'c-2',
      channel: 'email',
      username: 'alice',
    });
    const [code, password, confirm] = host.querySelectorAll<HTMLInputElement>('form input');
    await type(code, '654321');
    await type(password, 'New-Pass-7395!');
    await type(confirm, 'New-Pass-7395!');
    host.querySelector('form')!.dispatchEvent(new Event('submit'));
    await flush();

    expect(api.reset).toHaveBeenCalledWith({
      channel: 'email',
      code: '654321',
      newPassword: 'New-Pass-7395!',
      username: 'alice',
    });
    expect(host.querySelector('[role="alert"]')!.textContent).toBe(
      authError(serverError('password_reset_code_invalid')),
    );
    expect(onReset).not.toHaveBeenCalled();
    // 失败后新密码不留在页面上，验证码保留便于核对。
    expect(password.value).toBe('');
    expect(confirm.value).toBe('');
    expect(code.value).toBe('654321');
  });
});
