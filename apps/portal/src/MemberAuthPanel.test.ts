import { createApp, defineComponent, h, nextTick, ref } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { afterEach, describe, expect, it, vi } from 'vitest';

const mocked = vi.hoisted(() => ({
  authPost: vi.fn(),
  forgotOptions: vi.fn(),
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
}));

afterEach(() => {
  document.body.replaceChildren();
  mocked.authPost.mockReset();
  mocked.forgotOptions.mockReset();
  localStorage.removeItem('portalToken');
});

async function flush() {
  for (let i = 0; i < 5; i += 1) await nextTick();
}

async function mountPanel(signedIn: boolean) {
  const { default: MemberAuthPanel } = await import('./MemberAuthPanel.vue');
  mocked.forgotOptions.mockResolvedValue({ email: true, sms: false });
  const authenticated = ref(signedIn);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ component: { render: () => null }, path: '/member' }],
  });
  await router.push('/member');
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(
    defineComponent({
      setup: () => () => h(MemberAuthPanel, { authenticated: authenticated.value }),
    }),
  );
  app.use(router);
  app.mount(host);
  await flush();
  return { app, authenticated, host };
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
});
