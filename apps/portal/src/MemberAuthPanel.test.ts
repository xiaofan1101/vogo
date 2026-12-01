import { createApp, defineComponent, h, nextTick, ref } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('./member-auth', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./member-auth')>()),
  getAuthOptionsApi: async () => ({
    allowedPrefixes: ['+86'],
    providers: [],
    sms: true,
    smsRegistration: false,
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
});

async function flush() {
  for (let i = 0; i < 5; i += 1) await nextTick();
}

describe('member auth panel', () => {
  it('drops the previous member phone and password when the member session ends', async () => {
    const { default: MemberAuthPanel } = await import('./MemberAuthPanel.vue');
    const authenticated = ref(true);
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
});
