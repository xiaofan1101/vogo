import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import LoginPolicy from '../../../security/login-policy/index.vue';
import { configChangeValue } from '../config-change-value';
import ConfigPage from '../index.vue';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get, post: vi.fn() } }));
vi.mock('#/locales', () => ({ $t: (key: string) => key, $te: () => true }));
vi.mock('vue-router', () => ({
  onBeforeRouteLeave: vi.fn(),
  useRoute: () => ({ name: 'ConfigManagement', query: {} }),
  useRouter: () => ({ replace: vi.fn() }),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: ([code]: string[]) => code === 'security:login-policy:list',
  }),
}));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { tenantId: 'acme' } }) }));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.default?.()]);
    },
  },
}));

const setting = {
  defaultValue: '120',
  group: 'auth',
  inherit: true,
  key: 'auth.accessTokenExpireMinutes',
  kind: 'number',
  limit: '',
  locked: false,
  max: 1440,
  min: 5,
  name: '访问令牌有效分钟数',
  options: [],
  platformValue: '',
  remark: '',
  secretSet: false,
  source: 'custom',
  value: '90',
};
const systemSetting = {
  ...setting,
  key: 'monitor.telemetryRetentionDays',
  group: 'monitor',
  name: '监控数据保留天数',
};

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('config change history', () => {
  it('shows a missing value as the default or platform value', () => {
    expect(configChangeValue(null)).toBe('system.texts.configNotCustomized');
    expect(configChangeValue('')).toBe('');
    expect(configChangeValue('5')).toBe('5');
  });

  it('shows only whether a secret was set, never its content', () => {
    expect(configChangeValue('', true)).toBe('system.texts.secretConfigured');
    expect(configChangeValue(null, true)).toBe('system.texts.secretNotSet');
  });

  it.each([
    [ConfigPage, '/admin/config/changes', undefined],
    [LoginPolicy, '/admin/config/security/changes', 'login-policy'],
  ] as const)('opens only the authorized history for %s', async (page, endpoint, section) => {
    const selected = section ? setting : systemSetting;
    mocks.get.mockImplementation(async (url: string) => {
      if (url === '/admin/config/security/settings') return { items: [setting] };
      if (url === '/admin/config/settings') {
        return {
          groups: [{ key: 'monitor', title: '监控配置' }],
          items: [systemSetting],
          observability: null,
        };
      }
      if (url === endpoint) {
        return {
          items: [
            {
              createdAt: '2026-12-01 10:00:00',
              createdByName: '管理员',
              id: '1',
              key: selected.key,
              name: selected.name,
              newValue: '90',
              oldValue: null,
              secret: false,
            },
          ],
          total: 1,
        };
      }
      throw new Error(url);
    });
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({ render: () => h(page) });
    app.use(Antd);
    app.directive('access', {});
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    await flush();
    expect(mocks.get).not.toHaveBeenCalledWith(endpoint, expect.anything());

    [...document.querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.trim() === 'system.texts.configChanges')!
      .click();
    await flush();

    expect(mocks.get).toHaveBeenCalledWith(endpoint, {
      params: { ...(section ? { section } : {}), key: undefined, page: 1, pageSize: 10 },
    });
    const drawer = document.querySelector<HTMLElement>('.ant-drawer-content')!;
    expect(drawer.querySelector('.ant-drawer-title')?.textContent).toBe(
      'system.texts.configChanges',
    );
    const row = drawer.querySelector('.ant-table-tbody tr.ant-table-row')!;
    expect(row.textContent).toContain(selected.name);
    expect(row.textContent).toContain('system.texts.configNotCustomized');
    expect(row.textContent).toContain('管理员');
  });
});
