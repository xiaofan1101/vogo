import type { SecurityTarget } from '../actions';

import { createApp, h, nextTick, reactive, ref } from 'vue';

import Antd, { message, Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import AccountSecurity from '../index.vue';
const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  manage: vi.fn(),
  access: new Set<string>(),
  status: vi.fn(async () => ({ available: true, enabled: true })),
  userReset: vi.fn(),
  memberReset: vi.fn(),
  translated: new Set<string>(),
}));
vi.mock('#/api/account-security', () => ({
  getSecurityApi: mocks.get,
  manageSecurityApi: mocks.manage,
}));
vi.mock('#/api/member/member', () => ({ resetMemberMfaApi: mocks.memberReset }));
vi.mock('#/api/system/user-mfa', () => ({
  getMfaStatusApi: mocks.status,
  resetUserMfaApi: mocks.userReset,
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => mocks.access.has(code)),
  }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string) => (mocks.translated.has(key) ? `t:${key}` : key),
  $te: (key: string) => mocks.translated.has(key),
}));

const cleanups: Array<() => void> = [];
async function flush() {
  await nextTick();
  await new Promise((resolve) => setTimeout(resolve, 10));
  await nextTick();
}
afterEach(() => {
  Modal.destroyAll();
  message.destroy();
  cleanups.splice(0).forEach((f) => f());
  mocks.access.clear();
  mocks.translated.clear();
  vi.clearAllMocks();
  document.body.innerHTML = '';
});
// 像列表页一样：打开抽屉走 v-model:open 和 record，批量和单行确认调用组件暴露的 confirm。
async function mount(member: boolean, ids: string[]) {
  const refView = ref<InstanceType<typeof AccountSecurity>>();
  const state = reactive<{ open: boolean; record?: SecurityTarget }>({ open: false });
  const app = createApp({
    render: () =>
      h(AccountSecurity, {
        ref: refView,
        member,
        ids,
        selfId: '10',
        open: state.open,
        record: state.record,
        'onUpdate:open': (value: boolean) => (state.open = value),
      }),
  });
  app.use(Antd);
  const host = document.createElement('div');
  document.body.append(host);
  app.mount(host);
  cleanups.push(() => app.unmount());
  await flush();
  return {
    confirm: (...args: Parameters<InstanceType<typeof AccountSecurity>['confirm']>) =>
      refView.value!.confirm(...args),
    async open(record: SecurityTarget) {
      state.record = record;
      state.open = true;
      await flush();
    },
  };
}
function button(name: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (el) => el.textContent?.trim() === name,
  );
}
describe('account security drawer', () => {
  it('confirms a renamed account with its current identity and the login snapshot', async () => {
    mocks.get.mockResolvedValueOnce({ username: 'renamed', active: true });
    const view = await mount(false, []);
    const row = { id: '13', username: 'old-name', fromLoginLog: true };
    await view.open(row);
    await view.confirm('lock', row);
    await flush();
    for (const selector of ['.ant-drawer-title', '.ant-modal-body']) {
      const text = document.querySelector(selector)?.textContent;
      expect(text).toContain('renamed');
      expect(text).toContain('old-name');
      expect(text).toContain('#13');
    }
  });
  it('uses the ID and labels a snapshot when the current name is hidden', async () => {
    mocks.get.mockResolvedValueOnce({ active: true });
    const view = await mount(true, []);
    const row = { id: '27', username: 'old-name', fromLoginLog: true };
    await view.open(row);
    await view.confirm('lock', row);
    await flush();
    const text = document.querySelector('.ant-modal-body')?.textContent;
    expect(text).toContain('#27');
    expect(text).toContain('security.center.loginAccount old-name');
    expect(text).not.toContain('security.center.currentAccount');
  });
  it('separates policy and delivery and disables password actions on a passwordless member', async () => {
    mocks.access.add('member:tenant-member:delivery');
    mocks.get.mockResolvedValue({
      active: true,
      local: false,
      canMail: true,
      canSms: true,
      mailVerified: true,
      phoneVerified: false,
      mail: 'm***@example.org',
      bindings: [],
    });
    const view = await mount(true, []);
    await view.open({ id: '13', username: 'member' });
    await flush();
    expect(mocks.get).toHaveBeenCalledWith(true, '13');
    expect(button('security.reset-email')?.disabled).toBe(true);
    expect(button('security.reset-sms')?.disabled).toBe(true);
    expect(button('security.assist-password')?.disabled).toBe(false);
    expect(button('security.require-mfa')).toBeUndefined();
    expect(button('system.texts.resetMfa')).toBeUndefined();
  });
  it('requires operator verification and keeps the original cross-page selection while confirming', async () => {
    mocks.access.add('member:tenant-member:policy');
    const ids = ['12', '24'];
    const view = await mount(true, ids);
    view.confirm('cancel-mfa');
    ids.splice(0, 1);
    await flush();
    const ok = document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!;
    expect(ok.disabled).toBe(true);
    const pwd = document.querySelector<HTMLInputElement>(
      '.ant-modal input[autocomplete="one-time-code"]',
    )!;
    pwd.value = '012345';
    pwd.dispatchEvent(new Event('input'));
    await flush();
    ok.click();
    await flush();
    expect(mocks.manage).toHaveBeenCalledWith(
      true,
      expect.objectContaining({
        ids: ['12', '24'],
        action: 'cancel-mfa',
        operatorCode: '012345',
      }),
    );
  });
  it('does not ask for a code on actions that do not weaken protection', async () => {
    mocks.access.add('member:tenant-member:force-password-change');
    mocks.access.add('member:tenant-member:lock');
    const view = await mount(true, ['12']);
    for (const action of ['require', 'lock']) {
      view.confirm(action, { id: '12', username: 'member' });
      await flush();
      expect(document.querySelector('.ant-modal input[autocomplete="one-time-code"]')).toBeNull();
      document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
      await flush();
    }
    expect(mocks.manage).toHaveBeenCalledWith(
      true,
      expect.objectContaining({ action: 'require', operatorCode: '' }),
    );
    expect(mocks.manage).toHaveBeenCalledWith(
      true,
      expect.objectContaining({ action: 'lock', operatorCode: '' }),
    );
  });
  it('disables destructive actions on the current account even when it has permission', async () => {
    mocks.access.add('system:user:policy');
    mocks.access.add('system:user:resetMfa');
    mocks.get.mockResolvedValue({ local: true, mfaEnabled: true, mfaRequired: false });
    const view = await mount(false, []);
    await view.open({ id: '10', username: 'me' });
    await flush();
    expect(button('security.rebind')?.disabled).toBe(true);
    expect(button('system.texts.resetMfa')?.disabled).toBe(true);
    expect(mocks.manage).not.toHaveBeenCalled();
  });
  it.each([true, false])('requires a dynamic code to reset MFA (member %s)', async (member) => {
    const view = await mount(member, []);
    view.confirm('reset-mfa', { id: '13', username: 'target' });
    await flush();
    const field = document.querySelector<HTMLInputElement>(
      '.ant-modal input[autocomplete="one-time-code"]',
    )!;
    const ok = document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!;
    expect(ok.disabled).toBe(true);
    field.value = '012345';
    field.dispatchEvent(new Event('input'));
    await flush();
    ok.click();
    await flush();
    expect(member ? mocks.memberReset : mocks.userReset).toHaveBeenCalledWith('13', '012345');
    expect(mocks.manage).not.toHaveBeenCalled();
  });
  it('allows an external account to be required to enroll', async () => {
    mocks.access.add('system:user:policy');
    mocks.get.mockResolvedValue({ local: false, mfaEnabled: false, mfaRequired: false });
    const view = await mount(false, []);
    await view.open({ id: '13', username: 'external' });
    await flush();
    expect(button('security.require-mfa')?.disabled).toBe(false);
  });
  it.each([true, false])('blocks rebind when MFA is unavailable (member %s)', async (member) => {
    mocks.status.mockResolvedValueOnce({ available: false, enabled: false });
    const view = await mount(member, []);
    await view.confirm('rebind', { id: '13', username: 'target' });
    await vi.waitFor(() => expect(document.body.textContent).toContain('security.mfaNotSupported'));
    expect(document.querySelector('input[autocomplete="one-time-code"]')).toBeNull();
    expect(document.body.textContent).not.toContain('security.enableMfa');
    expect(mocks.manage).not.toHaveBeenCalled();
  });
  it('guides an unbound operator to setup before asking for a code', async () => {
    mocks.status.mockResolvedValueOnce({ available: true, enabled: false });
    const view = await mount(false, []);
    await view.confirm('reset-mfa', { id: '13', username: 'external' });
    await vi.waitFor(() => expect(document.body.textContent).toContain('security.enableMfaFirst'));
    expect(document.querySelector('input[autocomplete="one-time-code"]')).toBeNull();
    expect(mocks.userReset).not.toHaveBeenCalled();
  });
  it('does not offer in-app reminders to an account that cannot sign in', async () => {
    mocks.access.add('member:tenant-member:delivery');
    mocks.get.mockResolvedValue({ active: false, local: false, bindings: [], phoneVerified: true });
    const view = await mount(true, []);
    await view.open({ id: '13', username: 'member' });
    await flush();
    for (const action of [
      'notify',
      'assist-email',
      'assist-phone',
      'assist-password',
      'assist-unbind',
    ]) {
      expect(button(`security.${action}`)?.disabled).toBe(true);
    }
  });
  it('shows binding and sign-in codes in the current language and keeps unknown codes', async () => {
    mocks.access.add('member:tenant-member:security');
    ['member-auth.wechat_open', 'security.binding-active'].forEach((key) =>
      mocks.translated.add(key),
    );
    mocks.get.mockResolvedValue({
      active: true,
      bindings: [
        { provider: 'wechat_open', status: 'active', boundAt: '' },
        { provider: 'new_provider', status: 'new_status', boundAt: '' },
      ],
    });
    const view = await mount(true, []);
    await view.open({ id: '13', username: 'member' });
    await flush();
    const text = document.body.textContent ?? '';
    expect(text).toContain('t:member-auth.wechat_open');
    expect(text).toContain('t:security.binding-active');
    expect(text).toContain('new_provider');
    expect(text).toContain('new_status');
    // 原始编码只出现在翻译键里，不单独显示。
    expect(text).not.toMatch(/(?<!\.)wechat_open ·/);
  });
});
