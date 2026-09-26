import type { AgentManagerApi } from '#/api/agent-manager';

import { createApp, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import PackageDialog from '../agent-manager/configuration/components/package-dialog.vue';

const api = vi.hoisted(() => ({ readiness: vi.fn() }));
vi.mock('#/api/agent-manager', () => ({
  getAgentPackageReadinessApi: api.readiness,
  downloadAgentPackageApi: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/utils', () => ({ downloadFileFromBlob: vi.fn() }));

const cleanup: (() => void)[] = [];
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
});

describe('Agent package readiness', () => {
  it('renders the missing-template reason and an empty state without enabling download', async () => {
    api.readiness.mockResolvedValue({ ready: false, reasons: ['template_missing'], targets: [] });
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp(PackageDialog);
    const errors: unknown[] = [];
    app.config.errorHandler = (error) => errors.push(error);
    app.use(Antd);
    const dialog = app.mount(host) as unknown as {
      open: (configuration: AgentManagerApi.AgentConfiguration) => Promise<void>;
    };
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    await dialog.open({
      id: '11',
      environmentName: 'Production',
      environmentCode: 'production',
    } as AgentManagerApi.AgentConfiguration);
    for (let n = 0; n < 4; n++) {
      await nextTick();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    expect(api.readiness).toHaveBeenCalledWith('11');
    expect(errors).toEqual([]);
    const modal = document.querySelector('[role="dialog"]')!;
    expect(modal.textContent).toContain('readinessReasons.template_missing');
    expect(modal.querySelector('.ant-empty-description')?.textContent).toContain(
      'noAvailableTarget',
    );
    expect(
      modal.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')?.disabled,
    ).toBe(true);
  });
});
