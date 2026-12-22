import { createApp, h, nextTick } from 'vue';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../api';
import { authCopy, authError } from '../auth-copy';
import { interpolate } from '../copy';

/** 接口返回的会员认证报错：提示是服务端翻译好的文字，编码在 reason 里。 */
function serverError(code: string) {
  return new ApiError(`server:${code}`, 400, 20_002, `member_auth.${code}`);
}

const RECOVERY_CODES = Array.from(
  { length: 10 },
  (_, index) => `ABCD-EF${String(index).padStart(2, '0')}`,
);
const SETUP = {
  account: 'alice',
  issuer: 'Vogo',
  otpauthUri: 'otpauth://totp/Vogo:alice?secret=JBSWY3DPEHPK3PXP&issuer=Vogo',
  secret: 'JBSWY3DPEHPK3PXP',
};

const mocked = vi.hoisted(() => ({
  disable: vi.fn(),
  enable: vi.fn(),
  qr: vi.fn(),
  regenerate: vi.fn(),
  setup: vi.fn(),
  status: vi.fn(),
  writeText: vi.fn(),
}));

vi.mock('qrcode', () => ({ default: { toDataURL: mocked.qr } }));
vi.mock('../member-auth', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../member-auth')>()),
  disableMfaApi: mocked.disable,
  enableMfaApi: mocked.enable,
  getMfaStatusApi: mocked.status,
  regenerateRecoveryCodesApi: mocked.regenerate,
  setupMfaApi: mocked.setup,
}));

beforeEach(() => {
  mocked.qr.mockResolvedValue('data:image/png;base64,QR');
  mocked.writeText.mockResolvedValue(undefined);
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText: mocked.writeText },
  });
});
afterEach(() => {
  document.body.replaceChildren();
  for (const mock of Object.values(mocked)) mock.mockReset();
});

async function mountSettings(onMfaDisabled?: () => void) {
  const { default: MemberMfaSettings } = await import('./MemberMfaSettings.vue');
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(MemberMfaSettings, { onMfaDisabled }) });
  app.mount(host);
  await vi.waitFor(() => expect(host.querySelector('.mfa-tag')).not.toBeNull());
  return { app, host };
}

function button(host: HTMLElement, label: string): HTMLButtonElement {
  return [...host.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.trim() === label,
  )!;
}

function submitCode(host: HTMLElement, formSelector: string, value: string) {
  const form = host.querySelector<HTMLFormElement>(formSelector)!;
  const input = form.querySelector<HTMLInputElement>('input')!;
  input.value = value;
  input.dispatchEvent(new Event('input'));
  form.dispatchEvent(new Event('submit'));
}

describe('member two-step verification settings', () => {
  it('explains what turning it on changes and how to recover a lost phone', async () => {
    mocked.status.mockResolvedValue({ enabled: false, recoveryCodesLeft: 0 });
    const { app, host } = await mountSettings();

    expect(host.textContent).toContain(authCopy.mfaIntro);
    expect(host.textContent).toContain(authCopy.mfaLostHint);
    expect(host.querySelector('.mfa-tag')!.textContent?.trim()).toBe(authCopy.mfaOff);
    app.unmount();
  });

  it('shows the QR code and key, then the recovery codes once after turning it on', async () => {
    mocked.status
      .mockResolvedValueOnce({ enabled: false, recoveryCodesLeft: 0 })
      .mockResolvedValueOnce({ enabled: true, recoveryCodesLeft: 10 });
    mocked.setup.mockResolvedValue(SETUP);
    mocked.enable.mockResolvedValue({ recoveryCodes: RECOVERY_CODES });
    const { app, host } = await mountSettings();

    button(host, authCopy.mfaStart).click();
    await vi.waitFor(() =>
      expect(host.querySelector('.mfa-setup img')?.getAttribute('src')).toBe(
        'data:image/png;base64,QR',
      ),
    );
    expect(mocked.qr).toHaveBeenCalledWith(SETUP.otpauthUri, expect.any(Object));
    expect(host.querySelector('.mfa-secret')!.textContent).toBe('JBSW Y3DP EHPK 3PXP');
    button(host, authCopy.mfaCopySecret).click();
    await vi.waitFor(() => expect(mocked.writeText).toHaveBeenCalledWith(SETUP.secret));

    submitCode(host, '.mfa-setup', '123456');
    await vi.waitFor(() => expect(host.querySelectorAll('.mfa-recovery li')).toHaveLength(10));
    expect(mocked.enable).toHaveBeenCalledWith('123456');
    expect(host.querySelector('.mfa-recovery')!.textContent).toContain(authCopy.mfaRecoveryOnce);
    expect(host.querySelector('.mfa-setup')).toBeNull();
    await vi.waitFor(() =>
      expect(host.querySelector('.mfa-tag')!.textContent?.trim()).toBe(authCopy.mfaOn),
    );

    button(host, authCopy.mfaCopyCodes).click();
    await vi.waitFor(() =>
      expect(mocked.writeText).toHaveBeenLastCalledWith(RECOVERY_CODES.join('\n')),
    );
    button(host, authCopy.mfaSavedCodes).click();
    await nextTick();
    expect(host.querySelector('.mfa-recovery')).toBeNull();
    expect(host.textContent).toContain(interpolate(authCopy.mfaRecoveryLeft, { count: 10 }));
    app.unmount();
  });

  it('keeps the setup open and says why when the code is wrong', async () => {
    mocked.status.mockResolvedValue({ enabled: false, recoveryCodesLeft: 0 });
    mocked.setup.mockResolvedValue(SETUP);
    mocked.enable.mockRejectedValue(serverError('mfa_code_invalid'));
    const { app, host } = await mountSettings();
    button(host, authCopy.mfaStart).click();
    await vi.waitFor(() => expect(host.querySelector('.mfa-setup')).not.toBeNull());

    submitCode(host, '.mfa-setup', '000000');

    await vi.waitFor(() =>
      expect(host.querySelector('[role="status"]')?.textContent).toBe(
        authError(serverError('mfa_code_invalid')),
      ),
    );
    expect(host.querySelector('.mfa-setup')).not.toBeNull();
    expect(host.querySelector<HTMLInputElement>('.mfa-setup input')!.value).toBe('');
    app.unmount();
  });

  it('shows new recovery codes after confirming with a code', async () => {
    mocked.status.mockResolvedValue({ enabled: true, recoveryCodesLeft: 2 });
    mocked.regenerate.mockResolvedValue({ recoveryCodes: RECOVERY_CODES });
    const { app, host } = await mountSettings();
    expect(host.textContent).toContain(interpolate(authCopy.mfaRecoveryLeft, { count: 2 }));

    button(host, authCopy.mfaRegenerate).click();
    await nextTick();
    submitCode(host, '.mfa-regenerate', '654321');

    await vi.waitFor(() => expect(host.querySelectorAll('.mfa-recovery li')).toHaveLength(10));
    expect(mocked.regenerate).toHaveBeenCalledWith('654321');
    expect(host.textContent).toContain(authCopy.mfaRegenerated);
    app.unmount();
  });

  it('asks the page to end the session after turning it off', async () => {
    mocked.status.mockResolvedValue({ enabled: true, recoveryCodesLeft: 10 });
    mocked.disable.mockResolvedValue({});
    const disabled = vi.fn();
    const { app, host } = await mountSettings(disabled);

    button(host, authCopy.mfaDisable).click();
    await nextTick();
    submitCode(host, '.mfa-disable', 'ABCD-EFGH');

    await vi.waitFor(() => expect(disabled).toHaveBeenCalledTimes(1));
    expect(mocked.disable).toHaveBeenCalledWith('ABCD-EFGH');
    app.unmount();
  });

  it('reloads the state when it was already turned on elsewhere', async () => {
    mocked.status
      .mockResolvedValueOnce({ enabled: false, recoveryCodesLeft: 0 })
      .mockResolvedValueOnce({ enabled: true, recoveryCodesLeft: 10 });
    mocked.setup.mockRejectedValue(serverError('mfa_already_enabled'));
    const { app, host } = await mountSettings();

    button(host, authCopy.mfaStart).click();

    await vi.waitFor(() =>
      expect(host.querySelector('.mfa-tag')!.textContent?.trim()).toBe(authCopy.mfaOn),
    );
    expect(host.querySelector('[role="status"]')!.textContent).toBe(
      authError(serverError('mfa_already_enabled')),
    );
    app.unmount();
  });
});
