import { createApp, defineComponent, h, nextTick, reactive } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { copy } from '../copy';

const mocked = vi.hoisted(() => ({
  clear: () => {},
  load: async () => {},
  loginApi: vi.fn(),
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
  loginApi: mocked.loginApi,
  markMemberNoticesReadApi: vi.fn(),
  registerApi: vi.fn(),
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

beforeEach(() => {
  fakeSession();
  mocked.loginApi.mockReset();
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
