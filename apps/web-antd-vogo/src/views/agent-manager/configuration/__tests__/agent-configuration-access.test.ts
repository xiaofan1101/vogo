import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import ConfigurationPage from '../index.vue';

const state = vi.hoisted(() => ({
  authorities: vi.fn(),
  codes: [] as string[],
  configurations: vi.fn(),
  environments: vi.fn(),
}));
vi.mock('#/api/agent-manager', () => ({
  deleteCertificateAuthorityApi: vi.fn(),
  getAgentConfigurationsApi: state.configurations,
  getCertificateAuthoritiesApi: state.authorities,
  getRuntimeEnvironmentOptionsApi: state.environments,
  setAgentConfigurationStatusApi: vi.fn(),
  setCertificateAuthorityStatusApi: vi.fn(),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => state.codes.includes(code)),
  }),
}));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { tenantId: 'tenant-a' } }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
// 用两个按钮代替数据视图切换和回收站恢复后发出的事件。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(
      _: unknown,
      { emit, slots }: { emit: (event: 'change' | 'restored') => void; slots: Slots },
    ) {
      return () =>
        h('main', [
          h('button', { 'data-view-event': 'change', onClick: () => emit('change') }),
          h('button', { 'data-view-event': 'restored', onClick: () => emit('restored') }),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('../components/authority-editor.vue', () => ({ default: { render: () => null } }));
vi.mock('../components/configuration-editor.vue', () => ({ default: { render: () => null } }));
vi.mock('../components/gateway-certificate-panel.vue', () => ({ default: { render: () => null } }));
vi.mock('../components/package-dialog.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage(codes: string[]) {
  state.codes = codes;
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(ConfigurationPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

async function emitDataViewEvent(event: 'change' | 'restored') {
  document.querySelector<HTMLButtonElement>(`[data-view-event="${event}"]`)!.click();
  await flush();
}

function tabs() {
  return [...document.querySelectorAll('.ant-tabs-tab')].map((tab) => tab.textContent?.trim());
}

beforeEach(() => {
  state.environments.mockResolvedValue({ items: [] });
  state.configurations.mockResolvedValue({
    items: [
      {
        agentType: 'task',
        certificateAuthorityId: 'ca-1',
        certificateValidityDays: 90,
        environmentCode: 'production',
        environmentName: 'Production configuration',
        id: '11',
        status: 'enabled',
      },
    ],
    total: 1,
  });
  state.authorities.mockResolvedValue({
    items: [{ id: 'ca-1', name: 'Production CA', status: 'enabled' }],
    total: 1,
  });
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('Agent configuration page access', () => {
  it('shows and loads only the CA tab for CA managers', async () => {
    await mountPage(['agent-manager:ca:manage']);

    expect(tabs()).toEqual(['agent-manager.ca.tab']);
    expect(state.authorities).toHaveBeenCalledTimes(1);
    expect(state.configurations).not.toHaveBeenCalled();
    expect(document.querySelector('.ant-tabs-tabpane-active')?.textContent).toContain(
      'Production CA',
    );
  });

  it('shows and loads only the configuration tab for package operators', async () => {
    await mountPage(['agent-manager:configuration:package']);

    expect(tabs()).toEqual(['agent-manager.configuration.tab']);
    expect(state.configurations).toHaveBeenCalledTimes(1);
    expect(state.authorities).not.toHaveBeenCalled();
    expect(document.querySelector('.ant-tabs-tabpane-active')?.textContent).toContain(
      'Production configuration',
    );
  });

  it('shows and loads both tabs for configuration readers', async () => {
    await mountPage(['agent-manager:configuration:list']);

    expect(tabs()).toEqual(['agent-manager.configuration.tab', 'agent-manager.ca.tab']);
    expect(state.configurations).toHaveBeenCalledTimes(1);
    expect(state.authorities).toHaveBeenCalledTimes(1);
  });

  it('renders no tab and requests neither list without Agent configuration permissions', async () => {
    await mountPage([]);

    expect(tabs()).toEqual([]);
    expect(state.configurations).not.toHaveBeenCalled();
    expect(state.authorities).not.toHaveBeenCalled();
  });

  // 切换数据视图、从回收站恢复后重新加载时，也只请求有权限的列表，不发出会被后端拒绝的请求。
  describe.each(['change', 'restored'] as const)('after the data view emits %s', (event) => {
    it('reloads only the CA list for CA managers', async () => {
      await mountPage(['agent-manager:ca:manage']);
      state.authorities.mockClear();

      await emitDataViewEvent(event);

      expect(state.authorities).toHaveBeenCalledTimes(1);
      expect(state.configurations).not.toHaveBeenCalled();
    });

    it('reloads only the configuration list for package operators', async () => {
      await mountPage(['agent-manager:configuration:package']);
      state.configurations.mockClear();

      await emitDataViewEvent(event);

      expect(state.configurations).toHaveBeenCalledTimes(1);
      expect(state.authorities).not.toHaveBeenCalled();
    });
  });
});
