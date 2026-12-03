import { createApp, defineComponent, h, nextTick, reactive } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { copy } from '../copy';

const mocked = vi.hoisted(() => ({
  clear: () => {},
  getLegalVersionsApi: vi.fn(),
  load: async () => {},
  loginApi: vi.fn(),
  registerApi: vi.fn(),
  state: undefined as unknown as Record<string, unknown>,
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
  changePasswordApi: vi.fn(),
  checkinApi: vi.fn(),
  getLegalVersionsApi: mocked.getLegalVersionsApi,
  loginApi: mocked.loginApi,
  markMemberNoticesReadApi: vi.fn(),
  registerApi: mocked.registerApi,
  updateProfileApi: vi.fn(),
}));
vi.mock('../MemberAuthPanel.vue', () => ({
  default: defineComponent({
    name: 'MemberAuthPanel',
    setup: () => () => h('div', { class: 'auth-panel-stub' }),
  }),
}));

const PROFILE = { balance: 0, points: 0, userId: '1', username: 'alice' };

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
  const app = createApp(defineComponent({ setup: () => () => h(MemberPage) }));
  app.use(router);
  app.mount(host);
  await nextTick();
  return { app, host };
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
  mocked.loginApi.mockReset();
  mocked.registerApi.mockReset();
  mocked.getLegalVersionsApi.mockReset();
  mocked.getLegalVersionsApi.mockResolvedValue(LEGAL_VERSIONS);
});
afterEach(() => {
  document.body.replaceChildren();
});

describe('portal member page session state', () => {
  it('drops the typed password after a login request', async () => {
    mocked.loginApi.mockResolvedValue({ accessToken: 'token-1' });
    const { host } = await mountAt('/member');
    const [username, password] = host.querySelectorAll<HTMLInputElement>('.auth-box input');
    username!.value = 'alice';
    username!.dispatchEvent(new Event('input'));
    password!.value = 'secret-1';
    password!.dispatchEvent(new Event('input'));
    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();
    await vi.waitFor(() => expect(mocked.loginApi).toHaveBeenCalled());
    await nextTick();
    await nextTick();

    expect(password!.value).toBe('');
    expect(username!.value).toBe('alice');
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

  it('tells the member why a login failed', async () => {
    mocked.loginApi.mockRejectedValue(new Error('账号或密码错误'));
    const { host } = await mountAt('/member');
    host.querySelector<HTMLButtonElement>('.auth-box .primary-btn')!.click();

    await vi.waitFor(() =>
      expect(host.querySelector('[role="alert"]')?.textContent).toContain('账号或密码错误'),
    );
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
    username!.value = 'alice';
    username!.dispatchEvent(new Event('input'));
    password!.value = 'secret-1';
    password!.dispatchEvent(new Event('input'));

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
    expect(mocked.registerApi.mock.calls[0]![0]).toMatchObject({
      agreed: true,
      password: 'secret-1',
      username: 'alice',
      ...LEGAL_VERSIONS,
    });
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
});
