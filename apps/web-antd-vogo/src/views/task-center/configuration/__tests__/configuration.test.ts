import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, expect, it, vi } from 'vitest';

import Configuration from '../index.vue';

const api = vi.hoisted(() => ({ push: vi.fn(), allowed: false }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: api.push }) }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => api.allowed && codes.includes('agent-manager:node:list'),
  }),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/job-center', () => ({
  getTaskAgentConfigurationsApi: async () => ({
    items: [
      {
        environmentId: '9000000000313000001',
        environmentName: 'West',
        id: '2',
        status: 'enabled',
        revision: '7',
      },
    ],
    total: 1,
  }),
  getTaskEnvironmentOptionsApi: async () => ({ items: [] }),
  setTaskAgentConfigurationStatusApi: vi.fn(),
  updateTaskAgentConfigurationApi: vi.fn(),
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', slots.default?.());
    },
  },
}));
vi.mock('#/components/form-drawer.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/table-status-switch.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/table-batch-actions.vue', () => ({ default: { render: () => null } }));

afterEach(() => {
  history.replaceState(null, '');
  vi.clearAllMocks();
});
it.each([true, false])(
  'limits the link to agents in this environment with node permission %s',
  async (allowed) => {
    api.allowed = allowed;
    const host = document.createElement('div');
    const app = createApp(Configuration);
    app.use(Antd);
    app.directive('access', {});
    document.body.append(host);
    app.mount(host);
    try {
      for (let i = 0; i < 6; i++) await nextTick();
      expect(host.textContent).toContain('West');
      const link = [...host.querySelectorAll<HTMLButtonElement>('tbody button')].find(
        (b) => b.textContent?.trim() === 'task-center.configuration.nodes',
      );
      expect(Boolean(link)).toBe(allowed);
      link?.click();
      await nextTick();
      expect(api.push.mock.calls).toEqual(
        allowed
          ? [
              [
                {
                  path: '/agent-manager/nodes',
                  query: { environmentId: '9000000000313000001', agentType: 'task' },
                },
              ],
            ]
          : [],
      );
    } finally {
      app.unmount();
      host.remove();
    }
  },
);
