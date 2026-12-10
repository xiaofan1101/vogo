import { createApp, defineComponent, h, nextTick } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import Login from '../login.vue';

const providers = vi.hoisted(() => vi.fn());
vi.mock('#/api/core/tenant', () => ({
  getTenantPublicConfigApi: async () => ({ tenantId: 'default', systemName: 'Vogo' }),
}));
vi.mock('#/api/system/identity-source', () => ({
  getIdentityProvidersApi: providers,
  authorizeIdentityApi: vi.fn(),
}));
vi.mock('#/store', () => ({ useAuthStore: () => ({ loginLoading: false }) }));
vi.mock('#/api/core/auth', () => ({ getCaptchaApi: vi.fn() }));
vi.mock('#/composables/use-tenant-brand', () => ({
  applyTenantBrand: vi.fn(),
}));
vi.mock('@vben/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/common-ui', () => ({
  AuthenticationLogin: defineComponent({ setup: () => () => h('form') }),
  z: { string: () => ({ min: () => ({}) }) },
}));

const cleanup: (() => void)[] = [];
afterEach(() => cleanup.splice(0).forEach((dispose) => dispose()));

describe('login layout attribute inheritance', () => {
  it.each(['local', 'ldap', 'wecom', 'oauth2', 'oidc', 'saml'])(
    'keeps %s login inside the parent layout container',
    async (kind) => {
      providers.mockResolvedValue(
        kind === 'local' ? [] : [{ id: 'enterprise', kind, name: 'Enterprise' }],
      );
      const host = document.createElement('div');
      document.body.append(host);
      const app = createApp({
        render: () => h(Login, { class: 'side-content w-full md:max-w-md', 'data-side': 'right' }),
      });
      app.component(
        'ASelect',
        defineComponent({
          props: { value: String, options: Array },
          emits: ['update:value'],
          setup:
            (props, { emit }) =>
            () =>
              h(
                'select',
                {
                  value: props.value,
                  onChange: (event: Event) =>
                    emit('update:value', (event.target as HTMLSelectElement).value),
                },
                [
                  h('option', { value: 'local' }, 'Local'),
                  h('option', { value: 'enterprise' }, 'Enterprise'),
                ],
              ),
        }),
      );
      app.component(
        'AButton',
        defineComponent({
          setup:
            (_, { slots }) =>
            () =>
              h('button', slots.default?.()),
        }),
      );
      app.mount(host);
      cleanup.push(() => {
        app.unmount();
        host.remove();
      });
      await nextTick();
      await nextTick();
      if (kind !== 'local') {
        const select = host.querySelector('select')!;
        select.value = 'enterprise';
        select.dispatchEvent(new Event('change', { bubbles: true }));
        await nextTick();
      }
      const container = host.querySelector('.side-content[data-side="right"]');
      expect(container, 'login must inherit parent width and transition attributes').not.toBeNull();
      expect(container!.classList.contains('w-full')).toBe(true);
      expect(
        container!.querySelector(['ldap', 'local'].includes(kind) ? 'form' : 'button'),
      ).not.toBeNull();
      // 非本地登录要带身份源下拉框；本地登录不检查。
      const isSelectMissing = kind !== 'local' && container!.querySelector('select') === null;
      expect(isSelectMissing).toBe(false);
    },
  );
});
