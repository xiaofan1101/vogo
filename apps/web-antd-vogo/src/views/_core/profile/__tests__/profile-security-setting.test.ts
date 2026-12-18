import { createApp, defineComponent, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { buildRecoveryCodesText, groupSecret } from '../mfa-recovery';
import ProfileSecuritySetting from '../security-setting.vue';

const api = vi.hoisted(() => ({
  disableMfaApi: vi.fn(async () => undefined),
  enableMfaApi: vi.fn(),
  getMfaStatusApi: vi.fn(),
  regenerateRecoveryCodesApi: vi.fn(),
  setupMfaApi: vi.fn(),
}));

const user = vi.hoisted(() => ({
  setUserInfo: vi.fn(),
  userInfo: {
    homePath: '/workspace',
    mfaSetupRequired: true,
    tenantId: 'default',
    username: 'admin',
  } as Record<string, unknown>,
}));

const routing = vi.hoisted(() => ({ query: {} as Record<string, string>, replace: vi.fn() }));

vi.mock('#/api/request', () => ({ requestClient: { get: vi.fn(), post: vi.fn() } }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}${JSON.stringify(params)}` : key,
}));
vi.mock('#/api/system/user-mfa', () => api);
vi.mock('@vben/stores', () => ({ useUserStore: () => user }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { defaultHomePath: '/home' } } }));
vi.mock('vue-router', () => ({
  useRoute: () => ({ query: routing.query }),
  useRouter: () => ({ replace: routing.replace }),
}));
vi.mock('@vben/common-ui', () => ({
  QrCodeImage: defineComponent({
    props: { value: { default: '', type: String } },
    setup: (props) => () => h('img', { 'data-qrcode': props.value }),
  }),
}));

const codes = Array.from({ length: 10 }, (_, index) => `ABCD-EF${String(index).padStart(2, '2')}`);

let unmount: (() => void) | undefined;

afterEach(() => {
  unmount?.();
  unmount = undefined;
  document.body.replaceChildren();
  vi.clearAllMocks();
  routing.query = {};
  delete user.userInfo.localPassword;
});

async function settle() {
  for (let i = 0; i < 10; i += 1) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountSetting() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(ProfileSecuritySetting);
  app.use(Antd);
  app.mount(host);
  unmount = () => app.unmount();
  await settle();
  return host;
}

function byTestId(testId: string) {
  return document.querySelector<HTMLElement>(`[data-testid="${testId}"]`);
}

function typeInto(testId: string, value: string) {
  const input = byTestId(testId) as HTMLInputElement;
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
}

describe('profile two-factor verification', () => {
  // 绑定分三步，每步一屏：扫描二维码 → 输入动态码 → 保存恢复码。
  it('binds an authenticator step by step and shows the recovery codes once', async () => {
    api.getMfaStatusApi
      .mockResolvedValueOnce({
        available: true,
        enabled: false,
        recoveryCodesRemaining: 0,
        required: true,
      })
      .mockResolvedValueOnce({
        available: true,
        enabled: true,
        enabledAt: '2026-12-03T02:00:00Z',
        recoveryCodesRemaining: 10,
        required: true,
      });
    api.setupMfaApi.mockResolvedValue({
      account: 'admin@default',
      issuer: 'Vogo',
      otpauthUri: 'otpauth://totp/Vogo:admin%40default?secret=JBSWY3DPEHPK3PXP',
      secret: 'JBSWY3DPEHPK3PXP',
    });
    api.enableMfaApi.mockResolvedValue({ recoveryCodes: codes });
    await mountSetting();
    expect(byTestId('mfa-required-notice')).not.toBeNull();

    byTestId('mfa-start')!.click();
    await settle();
    expect(document.querySelector<HTMLElement>('[data-qrcode]')?.dataset.qrcode).toContain(
      'otpauth://totp/',
    );
    expect(byTestId('mfa-secret')!.textContent.trim()).toBe('JBSW Y3DP EHPK 3PXP');
    expect(byTestId('mfa-enable-code')).toBeNull();

    // 用鼠标点「下一步」时按钮先获得焦点；进入下一步后焦点要落到动态码输入框，可以直接输入。
    byTestId('mfa-next')!.focus();
    byTestId('mfa-next')!.click();
    await settle();
    expect(byTestId('mfa-step-scan')).toBeNull();
    expect(byTestId('mfa-enable-code')).not.toBeNull();
    expect(document.activeElement).toBe(byTestId('mfa-enable-code'));
    byTestId('mfa-back')!.click();
    await settle();
    expect(byTestId('mfa-secret')).not.toBeNull();
    byTestId('mfa-next')!.click();
    await settle();

    typeInto('mfa-enable-code', '12345');
    await settle();
    byTestId('mfa-confirm-enable')!.click();
    await settle();
    expect(api.enableMfaApi).not.toHaveBeenCalled();

    typeInto('mfa-enable-code', '123456');
    await settle();
    byTestId('mfa-confirm-enable')!.click();
    await settle();
    expect(api.enableMfaApi).toHaveBeenCalledWith('123456');
    expect(byTestId('mfa-step-verify')).toBeNull();
    expect(document.querySelectorAll('[data-testid="recovery-code"]')).toHaveLength(10);
    expect(user.setUserInfo).toHaveBeenCalledWith(
      expect.objectContaining({ mfaSetupRequired: false }),
    );

    byTestId('recovery-codes-done')!.click();
    await settle();
    expect(byTestId('mfa-recovery-codes')).toBeNull();
    expect(byTestId('mfa-recovery-remaining')!.textContent).toContain('"count":10');
  });

  it('allows external accounts to disable MFA without a local password', async () => {
    user.userInfo.localPassword = false;
    api.getMfaStatusApi.mockResolvedValue({
      available: true,
      enabled: true,
      required: false,
      recoveryCodesRemaining: 10,
    });
    await mountSetting();
    byTestId('mfa-disable')!.click();
    await settle();
    expect(document.querySelector('.ant-modal input[type="password"]')).toBeNull();
    const code = document.querySelector<HTMLInputElement>(
      '.ant-modal input[autocomplete="one-time-code"]',
    )!;
    code.value = '123456';
    code.dispatchEvent(new Event('input', { bubbles: true }));
    await settle();
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await settle();
    expect(api.disableMfaApi).toHaveBeenCalledWith({ code: '123456' });
  });

  it('explains that MFA is temporarily unavailable', async () => {
    api.getMfaStatusApi.mockResolvedValue({
      available: false,
      enabled: false,
      recoveryCodesRemaining: 0,
      required: false,
    });
    const host = await mountSetting();
    expect(host.textContent).toContain('core.mfa.unavailable');
    expect(byTestId('mfa-start')).toBeNull();
  });
});

describe('recovery code helpers', () => {
  it('writes every recovery code on its own line after the header', () => {
    const text = buildRecoveryCodesText(['AAAA-BBBB', 'CCCC-DDDD'], {
      account: 'Account: admin@default',
      createdAt: 'Generated at: now',
      note: 'Each code works once.',
      title: 'Recovery codes',
    });
    expect(text.split('\n')).toEqual([
      'Recovery codes',
      'Account: admin@default',
      'Generated at: now',
      'Each code works once.',
      '',
      'AAAA-BBBB',
      'CCCC-DDDD',
      '',
    ]);
  });

  it('groups the secret in blocks of four for manual entry', () => {
    expect(groupSecret('ABCDEFGHIJ')).toBe('ABCD EFGH IJ');
    expect(groupSecret('')).toBe('');
  });
});
