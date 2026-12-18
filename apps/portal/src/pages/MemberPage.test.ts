import { createApp, defineComponent, h, nextTick, reactive } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { authError } from '../auth-copy';
import { copy } from '../copy';

const mocked = vi.hoisted(() => ({
  ApiError: class extends Error {
    constructor(
      message: string,
      readonly status: number,
      readonly code?: number,
      readonly reason?: string,
    ) {
      super(message);
    }
  },
  clear: () => {},
  getCaptchaApi: vi.fn(),
  getLegalVersionsApi: vi.fn(),
  load: async () => {},
  loginApi: vi.fn(),
  registerApi: vi.fn(),
  state: undefined as unknown as Record<string, unknown>,
  updateProfileApi: vi.fn(),
  verifyMfaApi: vi.fn(),
}));

vi.mock('../member/use-member', () => ({
  MEMBER_TOKEN_KEY: 'portalToken',
  useMember: () => ({
    clear: () => mocked.clear(),
    load: () => mocked.load(),
    logout: async () => mocked.clear(),
    setHasLocalPassword: () => {},
    state: mocked.state,
  }),
}));
vi.mock('../api', () => ({
  ApiError: mocked.ApiError,
  CAPTCHA_REQUIRED_CODE: 30_006,
  changePasswordApi: vi.fn(),
  getCaptchaApi: mocked.getCaptchaApi,
  checkinApi: vi.fn(),
  getLegalVersionsApi: mocked.getLegalVersionsApi,
  loginApi: mocked.loginApi,
  markMemberNoticesReadApi: vi.fn(),
  registerApi: mocked.registerApi,
  updateProfileApi: mocked.updateProfileApi,
}));
vi.mock('../member-auth', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../member-auth')>()),
  verifyMfaApi: mocked.verifyMfaApi,
}));
// 安全面板的替身：一个按钮模拟注销完成，另一个模拟短信或第三方登录的第一步要求二次验证。
vi.mock('../MemberAuthPanel.vue', () => ({
  default: defineComponent({
    name: 'MemberAuthPanel',
    props: { authenticated: Boolean, profile: { type: Object, default: undefined } },
    emits: ['accountDeleted', 'mfaRequired'],
    setup:
      (props, { emit }) =>
      () =>
        h('div', [
          h(
            'button',
            {
              class: 'auth-panel-stub',
              'data-username': (props.profile as undefined | { username: string })?.username || '',
              onClick: () => emit('accountDeleted'),
              type: 'button',
            },
            'stub',
          ),
          h(
            'button',
            {
              class: 'auth-panel-mfa-stub',
              onClick: () => emit('mfaRequired', 't-sms'),
              type: 'button',
            },
            'mfa',
          ),
        ]),
  }),
}));

const PROFILE = {
  avatarAttachmentId: '',
  balance: 0,
  email: '',
  emailChangeAvailable: true,
  emailVerified: false,
  points: 0,
  userId: '1',
  username: 'alice',
};

async function mountAt(path: string) {
  const { default: MemberPage } = await import('./MemberPage.vue');
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { component: MemberPage, path: '/member' },
      { component: MemberPage, path: '/auth/member/callback' },
    ],
  });
  await router.push(path);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(MemberPage);
  app.use(router);
  app.mount(host);
  await nextTick();
  return { app, host };
}

function typeInto(input: HTMLInputElement, value: string) {
  input.value = value;
  input.dispatchEvent(new Event('input'));
}

function submitMfaCode(host: HTMLElement, value: string) {
  typeInto(host.querySelector<HTMLInputElement>('.mfa-verify input')!, value);
  host.querySelector('.mfa-verify form')!.dispatchEvent(new Event('submit'));
}

function securityTab(host: HTMLElement): HTMLButtonElement {
  return [...host.querySelectorAll<HTMLButtonElement>('.member-sidebar button')].find(
    (button) => button.textContent?.trim() === copy.security,
  )!;
}

function fakeSession() {
  mocked.state = reactive({
    balanceLogs: [],
    hasLocalPassword: true,
    loading: false,
    menus: [],
    notices: [],
    pointsLogs: [],
    profile: undefined as typeof PROFILE | undefined,
    session: 0,
  });
  mocked.clear = () => {
    Object.assign(mocked.state, {
      profile: undefined,
      session: (mocked.state.session as number) + 1,
    });
  };
  mocked.load = async () => {};
}

const LEGAL_VERSIONS = {
  privacyVersion: '2026-12-01T00:00:00Z',
  termsVersion: '2026-12-03T08:04:05Z',
};

beforeEach(() => {
  fakeSession();
  mocked.verifyMfaApi.mockReset();
  mocked.loginApi.mockReset();
  mocked.registerApi.mockReset();
  mocked.updateProfileApi.mockReset();
  mocked.getCaptchaApi.mockReset();
  mocked.getLegalVersionsApi.mockReset();
  mocked.getLegalVersionsApi.mockResolvedValue(LEGAL_VERSIONS);
});
afterEach(() => {
  document.body.replaceChildren();
  localStorage.removeItem('portalToken');
});

describe('portal member page session state', () => {
  it('drops the typed password after a login request', async () => {
    mocked.loginApi.mockResolvedValue({ accessToken: 'token-1' });
    const { host } = await mountAt('/member');
    const [username, password] = host.querySelectorAll<HTMLInputElement>('.auth-box input');
    username.value = 'alice';
    username.dispatchEvent(new Event('input'));
    password.value = 'secret-1';
    password.dispatchEvent(new Event('input'));
    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();
    await vi.waitFor(() => expect(mocked.loginApi).toHaveBeenCalled());
    await nextTick();
    await nextTick();

    expect(password.value).toBe('');
    expect(username.value).toBe('alice');
  });

  it('clears the previous member inputs when the member session ends', async () => {
    mocked.state.profile = { ...PROFILE };
    const { host } = await mountAt('/member');
    securityTab(host).click();
    await nextTick();
    const oldPassword = host.querySelector<HTMLInputElement>('.security-form input')!;
    oldPassword.value = 'old-secret';
    oldPassword.dispatchEvent(new Event('input'));

    mocked.clear();
    await nextTick();
    await nextTick();

    mocked.state.profile = { ...PROFILE, username: 'bob' };
    await nextTick();
    expect(host.querySelector('.security-form')).toBeNull();
    securityTab(host).click();
    await nextTick();
    expect(host.querySelector<HTMLInputElement>('.security-form input')!.value).toBe('');
  });

  it('titles the page after what it shows: login, register or the member center', async () => {
    const { host } = await mountAt('/member');
    // 测试里没有加载站点，标题只有页面名。
    expect(document.title).toBe(copy.login);

    [...host.querySelectorAll<HTMLButtonElement>('.auth-tabs button')]
      .find((button) => button.textContent?.trim() === copy.register)!
      .click();
    await nextTick();
    expect(document.title).toBe(copy.register);

    mocked.state.profile = { ...PROFILE };
    await nextTick();
    expect(document.title).toBe(copy.member);
  });

  // 本人注销的账号用原账号密码登录即恢复，页面告诉会员账号已恢复。
  it('tells the member when signing in restored a deleted account', async () => {
    mocked.loginApi.mockResolvedValue({ accessToken: 'token-1', restored: true });
    const { host } = await mountAt('/member');
    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();

    await vi.waitFor(() =>
      expect(host.querySelector('.feedback')?.textContent).toContain(copy.accountRestored),
    );
  });

  it('tells the member why a login failed', async () => {
    mocked.loginApi.mockRejectedValue(new Error('账号或密码错误'));
    const { host } = await mountAt('/member');
    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();

    await vi.waitFor(() =>
      expect(host.querySelector('[role="alert"]')?.textContent).toContain('账号或密码错误'),
    );
  });

  it('shows a captcha once the server asks for one and sends it with the next login', async () => {
    mocked.getCaptchaApi.mockResolvedValue({
      captchaId: 'c-1',
      image: 'data:image/png;base64,AAA',
    });
    mocked.loginApi
      .mockRejectedValueOnce(new mocked.ApiError('请输入图形验证码', 400, 30_006))
      .mockResolvedValueOnce({ accessToken: 'token-1' });
    const { host } = await mountAt('/member');
    expect(host.querySelector('.captcha-row')).toBeNull();
    const [username, password] = host.querySelectorAll<HTMLInputElement>('.auth-box input');
    username.value = 'alice';
    username.dispatchEvent(new Event('input'));
    password.value = 'secret-1';
    password.dispatchEvent(new Event('input'));
    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();

    await vi.waitFor(() =>
      expect(host.querySelector('.captcha-image img')?.getAttribute('src')).toBe(
        'data:image/png;base64,AAA',
      ),
    );
    const answer = host.querySelector<HTMLInputElement>('.captcha-row input')!;
    answer.value = ' abcde ';
    answer.dispatchEvent(new Event('input'));
    password.value = 'secret-1';
    password.dispatchEvent(new Event('input'));
    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();

    await vi.waitFor(() => expect(mocked.loginApi).toHaveBeenCalledTimes(2));
    expect(mocked.loginApi).toHaveBeenLastCalledWith(
      expect.objectContaining({
        captchaAnswer: 'abcde',
        captchaId: 'c-1',
        password: 'secret-1',
        username: 'alice',
      }),
    );
  });

  it('changes the captcha after every failed login and when the image is clicked', async () => {
    mocked.getCaptchaApi.mockResolvedValue({
      captchaId: 'c-2',
      image: 'data:image/png;base64,BBB',
    });
    mocked.loginApi
      .mockRejectedValueOnce(new mocked.ApiError('请输入图形验证码', 400, 30_006))
      .mockRejectedValueOnce(new mocked.ApiError('账号或密码错误', 400, 30_001));
    const { host } = await mountAt('/member');
    const submit = host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!;
    submit.click();
    await vi.waitFor(() => expect(mocked.getCaptchaApi).toHaveBeenCalledTimes(1));
    await vi.waitFor(() => expect(submit.disabled).toBe(false));
    submit.click();
    await vi.waitFor(() => expect(mocked.getCaptchaApi).toHaveBeenCalledTimes(2));
    host.querySelector<HTMLButtonElement>('.captcha-image')!.click();
    await vi.waitFor(() => expect(mocked.getCaptchaApi).toHaveBeenCalledTimes(3));
  });

  it('requires agreeing to the current agreements before registering', async () => {
    mocked.registerApi.mockResolvedValue({});
    const { host } = await mountAt('/member');
    [...host.querySelectorAll<HTMLButtonElement>('.auth-tabs button')]
      .find((button) => button.textContent?.trim() === copy.register)!
      .click();
    await vi.waitFor(() => expect(mocked.getLegalVersionsApi).toHaveBeenCalledTimes(1));
    const consent = host.querySelector('.legal-consent')!;
    // 「我已阅读并同意《用户协议》《隐私政策》」各段之间不多出空格。
    expect(consent.querySelector('label')!.textContent).toBe(
      copy.legalConsent + copy.legalConsentTerms + copy.legalConsentJoin + copy.legalConsentPrivacy,
    );
    expect([...consent.querySelectorAll('a')].map((link) => link.getAttribute('href'))).toEqual([
      '/legal/terms',
      '/legal/privacy',
    ]);
    const [username, password] = host.querySelectorAll<HTMLInputElement>('.auth-box input');
    username.value = 'alice';
    username.dispatchEvent(new Event('input'));
    password.value = 'secret-1';
    password.dispatchEvent(new Event('input'));

    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();
    await vi.waitFor(() =>
      expect(host.querySelector('[role="alert"]')?.textContent).toMatch(
        /《用户协议》|User Agreement/,
      ),
    );
    expect(mocked.registerApi).not.toHaveBeenCalled();

    const checkbox = consent.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    await vi.waitFor(() => expect(checkbox.disabled).toBe(false));
    checkbox.click();
    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();
    await vi.waitFor(() => expect(mocked.registerApi).toHaveBeenCalledTimes(1));
    expect(mocked.registerApi.mock.calls[0][0]).toMatchObject({
      agreed: true,
      password: 'secret-1',
      username: 'alice',
      ...LEGAL_VERSIONS,
    });
    // 注册不收集邮箱：邮箱在登录后的账号安全里用验证码绑定。
    expect(host.querySelector('.auth-box input[type="email"]')).toBeNull();
    expect(mocked.registerApi.mock.calls[0][0]).not.toHaveProperty('email');
  });

  it('shows the email read-only with its verification state and never saves it with the profile', async () => {
    mocked.updateProfileApi.mockResolvedValue({});
    mocked.state.profile = { ...PROFILE, email: 'alice@example.com', emailVerified: true };
    const { host } = await mountAt('/member');
    const email = host.querySelector<HTMLInputElement>(
      `input[readonly][title="${copy.emailHint}"]`,
    )!;
    expect(email.value).toBe('alice@example.com');
    expect(host.querySelector('.email-state')!.textContent?.trim()).toBe(copy.emailVerified);

    host.querySelector('form.form-grid')!.dispatchEvent(new Event('submit'));
    await vi.waitFor(() => expect(mocked.updateProfileApi).toHaveBeenCalledTimes(1));
    expect(mocked.updateProfileApi.mock.calls[0][0]).not.toHaveProperty('email');
  });

  it('signs the member out and says the account is deleted after self-service deletion', async () => {
    mocked.state.profile = { ...PROFILE };
    const { host } = await mountAt('/member');
    securityTab(host).click();
    await nextTick();
    const panel = host.querySelector<HTMLButtonElement>('.auth-panel-stub')!;
    expect(panel.dataset.username).toBe('alice');

    panel.click();
    await nextTick();

    expect(mocked.state.profile).toBeUndefined();
    expect(host.querySelector('.feedback')!.textContent?.trim()).toBe(copy.accountDeleted);
  });

  it('replaces the formatted notice body when the member opens another notice', async () => {
    mocked.state.profile = { ...PROFILE };
    mocked.state.notices = [
      { id: '1', title: '维护通知', content: '预计 **30 分钟**', isRead: true },
      { id: '2', title: '使用说明', content: '[查看文档](/docs) <em>示例</em>', isRead: true },
    ];
    const { host } = await mountAt('/member');
    const tab = [...host.querySelectorAll<HTMLButtonElement>('.member-sidebar button')].find(
      (button) => button.textContent?.trim() === copy.notices,
    );
    tab!.click();
    await nextTick();

    const notices = host.querySelectorAll<HTMLButtonElement>('.notice-list button');
    notices.item(0).click();
    await nextTick();
    expect(host.querySelector('article strong')?.textContent).toBe('30 分钟');

    notices.item(1).click();
    await nextTick();
    const article = host.querySelector('article')!;
    expect(article.querySelector('h3')?.textContent).toBe('使用说明');
    expect(article.querySelector('strong')).toBeNull();
    expect(article.querySelector('a')?.getAttribute('href')).toBe('/docs');
    expect(article.querySelector('em')).toBeNull();
    expect(article.textContent).toContain('<em>示例</em>');
  });

  it('labels each history column with what it shows', async () => {
    mocked.state.profile = { ...PROFILE };
    const { host } = await mountAt('/member');
    const headers = async (tabLabel: string) => {
      [...host.querySelectorAll<HTMLButtonElement>('.member-sidebar button')]
        .find((button) => button.textContent?.trim() === tabLabel)!
        .click();
      await nextTick();
      return [...host.querySelectorAll('.table-head span')].map((cell) => cell.textContent);
    };

    expect(await headers(copy.pointsHistory)).toEqual([
      copy.content,
      copy.points,
      copy.pointsBalance,
      copy.time,
    ]);
    expect(await headers(copy.balanceHistory)).toEqual([
      copy.content,
      copy.balanceBefore,
      copy.balanceAfter,
      copy.amount,
    ]);
  });

  it('keeps the security panel mounted for a signed-in member returning from a provider', async () => {
    mocked.state.profile = { ...PROFILE };
    const { host } = await mountAt('/auth/member/callback?flow=1&ticket=t');

    expect(host.querySelector('.auth-panel-stub')).not.toBeNull();
  });
  it('asks for the second step after the password and signs in with /member/mfa/verify', async () => {
    mocked.loginApi.mockResolvedValue({
      accessToken: '',
      mfaRequired: true,
      mfaTicket: 't-pwd',
      restored: false,
    });
    mocked.verifyMfaApi.mockResolvedValue({
      accessToken: 'token-mfa',
      restored: true,
      status: 'authenticated',
    });
    const { host } = await mountAt('/member');
    // 页面挂载时会读取一次会员资料；之后只在拿到令牌后再读取。
    const load = vi.fn(async () => {});
    mocked.load = load;
    const [username, password] = host.querySelectorAll<HTMLInputElement>('.auth-box input');
    typeInto(username, 'alice');
    typeInto(password, 'secret-1');
    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();

    await vi.waitFor(() => expect(host.querySelector('.mfa-verify')).not.toBeNull());
    expect(localStorage.getItem('portalToken')).toBeNull();
    expect(load).not.toHaveBeenCalled();
    expect(host.querySelector('.auth-tabs')).toBeNull();
    expect(host.querySelector('.auth-panel-stub')).toBeNull();

    submitMfaCode(host, '123456');
    await vi.waitFor(() => expect(localStorage.getItem('portalToken')).toBe('token-mfa'));
    expect(mocked.verifyMfaApi).toHaveBeenCalledWith('t-pwd', '123456');
    await vi.waitFor(() => expect(load).toHaveBeenCalledTimes(1));
    expect(host.querySelector('.mfa-verify')).toBeNull();
    await vi.waitFor(() =>
      expect(host.querySelector('.feedback')?.textContent).toContain(copy.accountRestored),
    );
  });

  it('finishes a SMS or social sign-in that needs the second step in the same place', async () => {
    mocked.verifyMfaApi.mockResolvedValue({ accessToken: 'token-sms', status: 'authenticated' });
    const { host } = await mountAt('/member');

    host.querySelector<HTMLButtonElement>('.auth-panel-mfa-stub')!.click();
    await nextTick();
    expect(host.querySelector('.mfa-verify')).not.toBeNull();
    submitMfaCode(host, 'ABCD-EFGH');

    await vi.waitFor(() => expect(localStorage.getItem('portalToken')).toBe('token-sms'));
    expect(mocked.verifyMfaApi).toHaveBeenCalledWith('t-sms', 'ABCD-EFGH');
  });

  it('goes back to the first step when the second-step ticket is no longer valid', async () => {
    mocked.loginApi.mockResolvedValue({ accessToken: '', mfaRequired: true, mfaTicket: 't-pwd' });
    mocked.verifyMfaApi.mockRejectedValue(
      new mocked.ApiError(
        'server:mfa_ticket_invalid',
        400,
        20_002,
        'member_auth.mfa_ticket_invalid',
      ),
    );
    const { host } = await mountAt('/member');
    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();
    await vi.waitFor(() => expect(host.querySelector('.mfa-verify')).not.toBeNull());

    submitMfaCode(host, '123456');

    await vi.waitFor(() => expect(host.querySelector('.mfa-verify')).toBeNull());
    expect(host.querySelector('.auth-tabs')).not.toBeNull();
    expect(host.querySelector('.auth-panel-stub')).not.toBeNull();
    expect(host.querySelector('[role="alert"]')?.textContent).toContain(
      authError(new Error('mfa_ticket_invalid')),
    );
    expect(localStorage.getItem('portalToken')).toBeNull();
  });
});
