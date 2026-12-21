import type { MemberProfile } from './api';

import { createApp, defineComponent, h, nextTick, ref } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { authCopy } from './auth-copy';
import { interpolate } from './copy';
import { newProof, storePending } from './member-auth';

const mocked = vi.hoisted(() => ({
  authPost: vi.fn(),
  disableMfa: vi.fn(),
  forgotOptions: vi.fn(),
  mfaStatus: vi.fn(),
  legalVersions: { privacyVersion: '2026-12-01T00:00:00Z', termsVersion: '2026-12-03T08:04:05Z' },
}));

vi.mock('./api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./api')>()),
  getLegalVersionsApi: async () => mocked.legalVersions,
  getPasswordForgotOptionsApi: mocked.forgotOptions,
}));
vi.mock('./member-auth', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./member-auth')>()),
  authPost: mocked.authPost,
  challengeFor: async () => 'challenge',
  getAuthOptionsApi: async () => ({
    allowedPrefixes: ['+86'],
    providers: [],
    sms: true,
    smsRegistration: true,
  }),
  getSecurityApi: async () => ({
    hasLocalPassword: true,
    identities: [],
    phone: '+86 138****0000',
    phoneId: '1',
  }),
  disableMfaApi: mocked.disableMfa,
  getMfaStatusApi: mocked.mfaStatus,
}));

beforeEach(() => {
  mocked.mfaStatus.mockResolvedValue({ enabled: false, recoveryCodesLeft: 0 });
});
afterEach(() => {
  document.body.replaceChildren();
  mocked.authPost.mockReset();
  mocked.disableMfa.mockReset();
  mocked.forgotOptions.mockReset();
  mocked.mfaStatus.mockReset();
  localStorage.removeItem('portalToken');
  sessionStorage.clear();
  history.replaceState(null, '', '/');
});

async function flush() {
  for (let i = 0; i < 5; i += 1) await nextTick();
}

function memberProfile(overrides: Partial<MemberProfile> = {}): MemberProfile {
  return {
    avatarAttachmentId: '',
    avatarUrl: '',
    balance: 0,
    birthday: '',
    deletedReleaseDays: 30,
    deletedRetentionYears: 10,
    email: '',
    emailChangeAvailable: true,
    emailVerified: false,
    gender: 0,
    groupId: '',
    id: '1',
    levelId: '',
    nickname: '',
    phone: '',
    points: 0,
    realName: '',
    registerAt: '',
    registerIp: '',
    status: 1,
    tenantId: 'default',
    tenantInMaintenance: false,
    userId: 'u1',
    username: 'alice',
    ...overrides,
  };
}

async function mountPanel(
  signedIn: boolean,
  profile?: MemberProfile,
  events: {
    onAccountDeleted?: () => void;
    onCredentialsChanged?: () => void;
    onMfaRequired?: (ticket: string) => void;
    onProfileChanged?: () => void;
  } = {},
) {
  const { default: MemberAuthPanel } = await import('./MemberAuthPanel.vue');
  mocked.forgotOptions.mockResolvedValue({ email: true, sms: false });
  const authenticated = ref(signedIn);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { component: { render: () => null }, path: '/member' },
      { component: { render: () => null }, name: 'member-callback', path: '/auth/member/callback' },
    ],
  });
  await router.push('/member');
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(
    defineComponent({
      setup: () => () =>
        h(MemberAuthPanel, { authenticated: authenticated.value, profile, ...events }),
    }),
  );
  app.use(router);
  app.mount(host);
  await flush();
  return { app, authenticated, host };
}

async function chooseAction(host: HTMLElement, value: string) {
  const select = host.querySelector<HTMLSelectElement>('select')!;
  select.value = value;
  select.dispatchEvent(new Event('change'));
  await flush();
}

async function proveWithPassword(host: HTMLElement) {
  const password = host.querySelector<HTMLInputElement>('.auth-proof input[type="password"]')!;
  password.value = 'current-secret';
  password.dispatchEvent(new Event('input'));
  host.querySelector('.auth-proof form')!.dispatchEvent(new Event('submit'));
  await vi.waitFor(() => expect(host.querySelector('.auth-proof')).toBeNull());
}

function typeInto(input: HTMLInputElement, value: string) {
  input.value = value;
  input.dispatchEvent(new Event('input'));
}

describe('member auth panel', () => {
  it('offers password recovery to visitors only', async () => {
    const { app, authenticated, host } = await mountPanel(false);
    expect(mocked.forgotOptions).toHaveBeenCalledTimes(1);
    expect(host.querySelector('.forgot-entry')).not.toBeNull();

    authenticated.value = true;
    await flush();

    expect(host.querySelector('.forgot-form')).toBeNull();
    app.unmount();
  });

  it('drops the previous member phone and password when the member session ends', async () => {
    const { app, authenticated, host } = await mountPanel(true);
    const phone = host.querySelector<HTMLInputElement>('.sms-form input[type="tel"]')!;
    phone.value = '+86 13800000000';
    phone.dispatchEvent(new Event('input'));
    const password = host.querySelector<HTMLInputElement>('.auth-proof input[type="password"]')!;
    password.value = 'old-secret';
    password.dispatchEvent(new Event('input'));

    authenticated.value = false;
    await flush();

    expect(host.querySelector<HTMLInputElement>('.sms-form input[type="tel"]')!.value).toBe('');
    expect(host.querySelector('.auth-proof')).toBeNull();
    app.unmount();
  });

  it('registers a new phone only after agreeing to the current agreements', async () => {
    mocked.authPost.mockImplementation(async (path: string) => {
      if (path === 'sms/send') return { challengeId: 'c1', deliveryStatus: 'sent', retryAfter: 60 };
      if (path === 'sms/verify') return { grant: 'g1', status: 'registration_required' };
      return { accessToken: 'token-1' };
    });
    const { app, host } = await mountPanel(false);
    const phone = host.querySelector<HTMLInputElement>('.sms-form input[type="tel"]')!;
    phone.value = '+86 13800000000';
    phone.dispatchEvent(new Event('input'));
    await flush();
    host.querySelector<HTMLButtonElement>('.sms-form > button')!.click();
    await vi.waitFor(() => expect(host.querySelector('.sms-form form')).not.toBeNull());
    const code = host.querySelector<HTMLInputElement>('.sms-form form input')!;
    code.value = '123456';
    code.dispatchEvent(new Event('input'));
    host.querySelector('.sms-form form')!.dispatchEvent(new Event('submit'));
    await vi.waitFor(() =>
      expect(host.querySelector('.auth-confirm .legal-consent')).not.toBeNull(),
    );

    const confirm = host.querySelector<HTMLButtonElement>('.auth-confirm > button')!;
    const checkbox = host.querySelector<HTMLInputElement>('.legal-consent input')!;
    await vi.waitFor(() => expect(checkbox.disabled).toBe(false));
    expect(confirm.disabled).toBe(true);
    checkbox.click();
    await flush();
    confirm.click();
    await vi.waitFor(() =>
      expect(mocked.authPost).toHaveBeenCalledWith('sms/register/confirm', {
        challengeId: 'c1',
        confirm: true,
        grant: 'g1',
        verifier: expect.any(String),
        ...mocked.legalVersions,
      }),
    );
    app.unmount();
  });

  it('disables changing the email and says why while platform email is not ready', async () => {
    const { app, host } = await mountPanel(
      true,
      memberProfile({ email: 'typed@example.com', emailChangeAvailable: false }),
    );
    const option = host.querySelector<HTMLOptionElement>('option[value="change_email"]')!;
    expect(option.disabled).toBe(true);
    expect(host.textContent).toContain(authCopy.emailUnavailable);
    expect(host.querySelector('.auth-tag')!.textContent).toContain(authCopy.emailUnverified);
    expect(host.querySelector('option[value="unbind_email"]')).not.toBeNull();
    app.unmount();
  });

  it('changes the email with a change_email grant and a code sent to the new address', async () => {
    mocked.authPost.mockImplementation(async (path: string) => {
      if (path === 'security/reauth/password') return { grant: 'g-email' };
      if (path === 'email/code') return { expiresIn: 600, retryAfter: 60 };
      return {};
    });
    const profileChanged = vi.fn();
    const { app, host } = await mountPanel(
      true,
      memberProfile({ email: 'old@example.com', emailVerified: true }),
      { onProfileChanged: profileChanged },
    );
    expect(host.querySelector('.auth-tag.verified')).not.toBeNull();
    await chooseAction(host, 'change_email');
    await proveWithPassword(host);
    expect(mocked.authPost).toHaveBeenCalledWith('security/reauth/password', {
      action: 'change_email',
      password: 'current-secret',
    });

    typeInto(
      host.querySelector<HTMLInputElement>('.email-form input[type="email"]')!,
      'new@example.com',
    );
    await flush();
    host.querySelector<HTMLButtonElement>('.email-form > button')!.click();
    await vi.waitFor(() => expect(host.querySelector('.email-form form')).not.toBeNull());
    expect(mocked.authPost).toHaveBeenCalledWith('email/code', {
      email: 'new@example.com',
      grant: 'g-email',
    });
    expect(host.querySelector<HTMLButtonElement>('.email-form > button')!.disabled).toBe(true);

    typeInto(host.querySelector<HTMLInputElement>('.email-form form input')!, '123456');
    host.querySelector('.email-form form')!.dispatchEvent(new Event('submit'));
    await vi.waitFor(() => expect(profileChanged).toHaveBeenCalledTimes(1));
    expect(mocked.authPost).toHaveBeenCalledWith('email/change', {
      code: '123456',
      email: 'new@example.com',
      grant: 'g-email',
    });
    expect(host.textContent).toContain(authCopy.emailChanged);
    app.unmount();
  });

  it('removes the email with its own grant', async () => {
    mocked.authPost.mockImplementation(async (path: string) =>
      path === 'security/reauth/password' ? { grant: 'g-unbind' } : {},
    );
    const profileChanged = vi.fn();
    const { app, host } = await mountPanel(
      true,
      memberProfile({ email: 'old@example.com', emailVerified: true }),
      { onProfileChanged: profileChanged },
    );
    await chooseAction(host, 'unbind_email');
    await proveWithPassword(host);
    const remove = [...host.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === authCopy.unbindEmail,
    )!;
    remove.click();
    await vi.waitFor(() => expect(profileChanged).toHaveBeenCalledTimes(1));
    expect(mocked.authPost).toHaveBeenCalledWith('email/unbind', { grant: 'g-unbind' });
    app.unmount();
  });

  // 注销说明告诉会员几天内重新登录即可恢复、满期释放账号名和手机号、账号保留几年；天数和年数来自资料接口。
  it('shows how long a deleted account is kept and blocks deletion while a balance remains', async () => {
    const { app, host } = await mountPanel(
      true,
      memberProfile({ balance: 500, deletedReleaseDays: 30, deletedRetentionYears: 7, points: 30 }),
    );
    const zone = host.querySelector('.account-section.danger-zone')!;
    expect(zone.textContent).toContain(
      interpolate(authCopy.deleteConsequences, { days: 30, points: 30, years: 7 }),
    );
    expect(zone.textContent).not.toContain('{years}');
    expect(zone.textContent).not.toContain('{days}');
    expect(zone.textContent).toContain(interpolate(authCopy.deleteBlocked, { balance: 500 }));
    expect(host.querySelector<HTMLOptionElement>('option[value="delete_account"]')!.disabled).toBe(
      true,
    );
    app.unmount();
  });

  it('deletes the account after re-authentication and typing the account name', async () => {
    mocked.authPost.mockImplementation(async (path: string) =>
      path === 'security/reauth/password' ? { grant: 'g-delete' } : {},
    );
    const accountDeleted = vi.fn();
    const { app, host } = await mountPanel(true, memberProfile({ points: 30 }), {
      onAccountDeleted: accountDeleted,
    });
    expect(host.querySelector('.auth-warning')).toBeNull();
    await chooseAction(host, 'delete_account');
    await proveWithPassword(host);
    const form = host.querySelector('form.danger-zone')!;
    const submit = form.querySelector<HTMLButtonElement>('button.danger')!;
    typeInto(form.querySelector('input')!, 'someone');
    await flush();
    expect(submit.disabled).toBe(true);
    typeInto(form.querySelector('input')!, ' Alice ');
    await flush();
    expect(submit.disabled).toBe(false);
    form.dispatchEvent(new Event('submit'));
    await vi.waitFor(() => expect(accountDeleted).toHaveBeenCalledTimes(1));
    expect(mocked.authPost).toHaveBeenCalledWith('account/delete', {
      grant: 'g-delete',
      username: ' Alice ',
    });
    app.unmount();
  });

  // 开启了二次验证的会员短信验证通过后没有令牌，交给会员页进入第二步。
  it('hands a SMS sign-in that needs two-step verification to the second step', async () => {
    mocked.authPost.mockImplementation(async (path: string) => {
      if (path === 'sms/send') return { challengeId: 'c1', deliveryStatus: 'sent', retryAfter: 60 };
      if (path === 'sms/verify') return { mfaTicket: 't-sms', status: 'mfa_required' };
      return {};
    });
    const mfaRequired = vi.fn();
    const { app, host } = await mountPanel(false, undefined, { onMfaRequired: mfaRequired });
    typeInto(
      host.querySelector<HTMLInputElement>('.sms-form input[type="tel"]')!,
      '+86 13800000000',
    );
    await flush();
    host.querySelector<HTMLButtonElement>('.sms-form > button')!.click();
    await vi.waitFor(() => expect(host.querySelector('.sms-form form')).not.toBeNull());
    typeInto(host.querySelector<HTMLInputElement>('.sms-form form input')!, '123456');
    host.querySelector('.sms-form form')!.dispatchEvent(new Event('submit'));

    await vi.waitFor(() => expect(mfaRequired).toHaveBeenCalledWith('t-sms'));
    expect(localStorage.getItem('portalToken')).toBeNull();
    app.unmount();
  });

  it('hands a social sign-in that needs two-step verification to the same second step', async () => {
    const verifier = newProof();
    storePending({
      action: 'bind',
      createdAt: Date.now(),
      flowId: '100',
      purpose: 'login',
      verifier,
    });
    history.replaceState(null, '', '/auth/member/callback?flow=100&ticket=oauth-ticket');
    mocked.authPost.mockResolvedValue({ mfaTicket: 't-oauth', status: 'mfa_required' });
    const mfaRequired = vi.fn();
    const { app } = await mountPanel(false, undefined, { onMfaRequired: mfaRequired });

    await vi.waitFor(() => expect(mfaRequired).toHaveBeenCalledWith('t-oauth'));
    expect(mocked.authPost).toHaveBeenCalledWith('oauth/complete', {
      ticket: 'oauth-ticket',
      verifier,
    });
    expect(localStorage.getItem('portalToken')).toBeNull();
    app.unmount();
  });

  // 关闭二次验证后服务端让本人所有会话失效：面板提示重新登录，会员页结束本地会话。
  it('ends the member session after two-step verification is turned off', async () => {
    mocked.mfaStatus.mockResolvedValue({ enabled: true, recoveryCodesLeft: 9 });
    mocked.disableMfa.mockResolvedValue({});
    const credentialsChanged = vi.fn();
    const { app, host } = await mountPanel(true, memberProfile(), {
      onCredentialsChanged: credentialsChanged,
    });
    await vi.waitFor(() => expect(host.textContent).toContain(authCopy.mfaDisable));
    [...host.querySelectorAll<HTMLButtonElement>('.mfa-settings button')]
      .find((button) => button.textContent?.trim() === authCopy.mfaDisable)!
      .click();
    await flush();
    typeInto(host.querySelector<HTMLInputElement>('.mfa-disable input')!, 'ABCD-EFGH');
    host.querySelector('.mfa-disable')!.dispatchEvent(new Event('submit'));

    await vi.waitFor(() => expect(credentialsChanged).toHaveBeenCalledTimes(1));
    expect(mocked.disableMfa).toHaveBeenCalledWith('ABCD-EFGH');
    expect(host.querySelector('[role="status"]')!.textContent).toBe(authCopy.mfaDisabledRelogin);
    app.unmount();
  });
});
