import { createApp, defineComponent, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { buildRecoveryCodesText, groupSecret } from '../_core/profile/mfa-recovery';
import ProfileSecuritySetting from '../_core/profile/security-setting.vue';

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
  it('binds an authenticator, shows the recovery codes once and returns home when MFA was required', async () => {
    routing.query = { forceMfa: '1', tab: 'security' };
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
        enabledAt: '2026-12-03 10:00:00',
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
    expect(document.querySelector('[data-qrcode]')?.getAttribute('data-qrcode')).toContain(
      'otpauth://totp/',
    );
    expect(byTestId('mfa-secret')!.textContent!.trim()).toBe('JBSW Y3DP EHPK 3PXP');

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
    expect(document.querySelectorAll('[data-testid="recovery-code"]')).toHaveLength(10);
    expect(user.setUserInfo).toHaveBeenCalledWith(
      expect.objectContaining({ mfaSetupRequired: false }),
    );

    byTestId('recovery-codes-done')!.click();
    await settle();
    expect(byTestId('mfa-recovery-codes')).toBeNull();
    expect(byTestId('mfa-recovery-remaining')!.textContent).toContain('"count":10');
    expect(routing.replace).toHaveBeenCalledWith('/workspace');
  });

  it('explains that enterprise identity accounts cannot enable MFA here', async () => {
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
