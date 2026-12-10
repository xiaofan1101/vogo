import { createApp, h, nextTick } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../api';
import { authError } from '../auth-copy';

/** 接口返回的会员认证报错：提示是服务端翻译好的文字，编码在 reason 里。 */
function serverError(code: string) {
  return new ApiError(`server:${code}`, 400, 20_002, `member_auth.${code}`);
}

const mocked = vi.hoisted(() => ({ verify: vi.fn() }));

vi.mock('../member-auth', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../member-auth')>()),
  verifyMfaApi: mocked.verify,
}));

afterEach(() => {
  document.body.replaceChildren();
  mocked.verify.mockReset();
});

async function mountVerify(events: {
  onCancel?: () => void;
  onExpired?: () => void;
  onVerified?: (accessToken: string, restored: boolean) => void;
}) {
  const { default: MemberMfaVerify } = await import('./MemberMfaVerify.vue');
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(MemberMfaVerify, { ticket: 't-1', ...events }) });
  app.mount(host);
  await nextTick();
  return { app, host };
}

function submitCode(host: HTMLElement, value: string) {
  const input = host.querySelector<HTMLInputElement>('.mfa-verify input')!;
  input.value = value;
  input.dispatchEvent(new Event('input'));
  host.querySelector('.mfa-verify form')!.dispatchEvent(new Event('submit'));
}

describe('member two-step verification', () => {
  it('says why a wrong code failed and lets the member try again', async () => {
    mocked.verify
      .mockRejectedValueOnce(serverError('mfa_code_invalid'))
      .mockResolvedValueOnce({ accessToken: 'token-1', restored: true, status: 'authenticated' });
    const verified = vi.fn();
    const expired = vi.fn();
    const { app, host } = await mountVerify({ onExpired: expired, onVerified: verified });

    submitCode(host, '000000');
    await vi.waitFor(() =>
      expect(host.querySelector('[role="alert"]')?.textContent).toBe(
        authError(serverError('mfa_code_invalid')),
      ),
    );
    expect(host.querySelector<HTMLInputElement>('.mfa-verify input')!.value).toBe('');
    expect(expired).not.toHaveBeenCalled();

    submitCode(host, ' abcd-efgh ');
    await vi.waitFor(() => expect(verified).toHaveBeenCalledWith('token-1', true));
    expect(mocked.verify).toHaveBeenLastCalledWith('t-1', 'abcd-efgh');
    app.unmount();
  });

  it('stays on this step when sign-in is rate limited or unavailable', async () => {
    mocked.verify.mockRejectedValueOnce(serverError('auth_rate_limited'));
    const expired = vi.fn();
    const { app, host } = await mountVerify({ onExpired: expired });

    submitCode(host, '123456');

    await vi.waitFor(() =>
      expect(host.querySelector('[role="alert"]')?.textContent).toBe(
        authError(serverError('auth_rate_limited')),
      ),
    );
    expect(expired).not.toHaveBeenCalled();
    app.unmount();
  });

  it('sends the member back to the first step when the ticket is no longer valid', async () => {
    mocked.verify.mockRejectedValueOnce(serverError('mfa_ticket_invalid'));
    const expired = vi.fn();
    const { app, host } = await mountVerify({ onExpired: expired });

    submitCode(host, '123456');

    await vi.waitFor(() => expect(expired).toHaveBeenCalledTimes(1));
    app.unmount();
  });
});
