import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import AccountSecurity from '../index.vue';
const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  manage: vi.fn(),
  access: new Set<string>(),
  userInfo: { localPassword: true } as { localPassword?: boolean },
  translated: new Set<string>(),
}));
vi.mock('#/api/account-security', () => ({
  getSecurityApi: mocks.get,
  manageSecurityApi: mocks.manage,
}));
vi.mock('#/api/member/member', () => ({ resetMemberMfaApi: vi.fn() }));
vi.mock('#/api/system/user-mfa', () => ({ resetUserMfaApi: vi.fn() }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => mocks.access.has(code)),
  }),
}));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: mocks.userInfo }) }));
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
  cleanups.splice(0).forEach((f) => f());
  mocks.access.clear();
  mocks.translated.clear();
  mocks.userInfo = { localPassword: true };
  vi.clearAllMocks();
  document.body.innerHTML = '';
});
async function mount(member: boolean, ids: string[]) {
  const refView = ref<InstanceType<typeof AccountSecurity>>();
  const app = createApp({
    render: () => h(AccountSecurity, { ref: refView, member, ids, selfId: '10' }),
  });
  app.use(Antd);
  const host = document.createElement('div');
  document.body.append(host);
  app.mount(host);
  cleanups.push(() => app.unmount());
  await flush();
  return refView.value!;
}
function button(name: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (el) => el.textContent?.trim() === name,
  );
}
describe('account security drawer', () => {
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
    const pwd = document.querySelector<HTMLInputElement>('.ant-modal input[type="password"]')!;
    pwd.value = 'operator-test';
    pwd.dispatchEvent(new Event('input'));
    await flush();
    ok.click();
    await flush();
    expect(mocks.manage).toHaveBeenCalledWith(
      true,
      expect.objectContaining({
        ids: ['12', '24'],
        action: 'cancel-mfa',
        password: 'operator-test',
      }),
    );
  });
  it('does not ask for a password on actions that do not weaken protection', async () => {
    mocks.access.add('member:tenant-member:force-password-change');
    mocks.access.add('member:tenant-member:lock');
    const view = await mount(true, ['12']);
    for (const action of ['require', 'lock']) {
      view.confirm(action, { id: '12', username: 'member' });
      await flush();
      expect(document.querySelector('.ant-modal input[type="password"]')).toBeNull();
      document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
      await flush();
    }
    expect(mocks.manage).toHaveBeenCalledWith(
      true,
      expect.objectContaining({ action: 'require', password: '' }),
    );
    expect(mocks.manage).toHaveBeenCalledWith(
      true,
      expect.objectContaining({ action: 'lock', password: '' }),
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
  it('lets an operator without a local password confirm without typing one', async () => {
    mocks.userInfo = { localPassword: false };
    mocks.access.add('member:tenant-member:policy');
    const view = await mount(true, []);
    view.confirm('cancel-mfa', { id: '13', username: 'member' });
    await flush();
    expect(document.querySelector('.ant-modal input[type="password"]')).toBeNull();
    const ok = document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!;
    expect(ok.disabled).toBe(false);
    ok.click();
    await flush();
    expect(mocks.manage).toHaveBeenCalledWith(
      true,
      expect.objectContaining({ ids: ['13'], action: 'cancel-mfa', password: '' }),
    );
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
