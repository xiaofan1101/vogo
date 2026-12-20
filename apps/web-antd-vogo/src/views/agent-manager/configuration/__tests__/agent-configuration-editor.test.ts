import type { AgentManagerApi } from '#/api/agent-manager';

import { createApp, h, nextTick, reactive } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import ConfigurationEditor from '../components/configuration-editor.vue';

const api = vi.hoisted(() => ({ authorities: vi.fn(), save: vi.fn() }));
vi.mock('#/api/agent-manager', () => ({
  getCertificateAuthoritiesApi: api.authorities,
  createAgentConfigurationApi: api.save,
  updateAgentConfigurationApi: api.save,
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));

const cleanup: (() => void)[] = [];
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function authority(id: string, name: string) {
  return {
    id,
    name,
    environmentId: 'env-1',
    status: 'enabled',
  } as AgentManagerApi.CertificateAuthority;
}

async function openEditor(reload: () => Promise<void>) {
  const host = document.createElement('div');
  document.body.append(host);
  const state = reactive({ open: false });
  const record: AgentManagerApi.AgentConfiguration = {
    agentType: 'task',
    certificateAuthorityId: 'ca-1',
    certificateValidityDays: 90,
    createdAt: '',
    createdBy: '',
    createdByName: '',
    environmentCode: 'production',
    environmentId: 'env-1',
    environmentName: 'Production',
    id: '11',
    revision: '1',
    status: 'enabled',
    updatedAt: '',
    updatedBy: '',
    updatedByName: '',
  };
  const app = createApp({
    render: () =>
      h(ConfigurationEditor, {
        environments: [{ code: 'production', id: 'env-1', isDefault: true, name: 'Production' }],
        open: state.open,
        record,
        reload,
        'onUpdate:open': (value: boolean) => (state.open = value),
      }),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  state.open = true;
  await flush();
}

function formItem(label: string) {
  return [...document.querySelectorAll<HTMLElement>('[role="dialog"] .ant-form-item')].find(
    (item) =>
      item.querySelector('.ant-form-item-label')?.textContent?.trim() ===
      `agent-manager.configuration.${label}`,
  )!;
}

describe('agent configuration editor', () => {
  it('binds an enabled CA of the same environment and caps certificate validity at 3650 days', async () => {
    api.authorities.mockResolvedValue({
      items: [authority('ca-1', 'Production CA'), authority('ca-2', 'Rotated CA')],
      total: 2,
    });
    api.save.mockResolvedValue({ id: '11' });
    const reload = vi.fn().mockResolvedValue(undefined);
    await openEditor(reload);

    expect(api.authorities).toHaveBeenCalledWith({
      environmentId: 'env-1',
      page: 1,
      pageSize: 200,
      status: 'enabled',
    });
    const authoritySelect = formItem('certificateAuthority');
    expect(authoritySelect.querySelector('.ant-select-selection-item')?.textContent).toBe(
      'Production CA',
    );
    authoritySelect
      .querySelector<HTMLElement>('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((option) => option.textContent?.trim() === 'Rotated CA')!
      .click();
    await flush();
    const validity = formItem('certificateValidity').querySelector<HTMLInputElement>('input')!;
    validity.value = '5000';
    validity.dispatchEvent(new Event('input', { bubbles: true }));
    validity.dispatchEvent(new FocusEvent('blur'));
    await flush();
    document
      .querySelector<HTMLButtonElement>('[role="dialog"] .ant-modal-footer .ant-btn-primary')!
      .click();
    await flush();

    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({
        certificateAuthorityId: 'ca-2',
        certificateValidityDays: 3650,
        environmentId: 'env-1',
        id: '11',
      }),
    );
    expect(reload).toHaveBeenCalledTimes(1);
  });
});
