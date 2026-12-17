import type { TenantApi } from '#/api/tenant/tenant';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import ProvisioningPanel from '../provisioning-panel.vue';

const api = vi.hoisted(() => ({ cancel: vi.fn(), list: vi.fn(), retry: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/tenant/tenant', () => ({
  cancelTenantProvisionApi: api.cancel,
  getTenantProvisionListApi: api.list,
  retryTenantProvisionApi: api.retry,
}));

const cleanup: (() => void)[] = [];

function provision(
  id: string,
  state: TenantApi.ProvisionState,
  error = '',
): TenantApi.ProvisionItem {
  return { createdAt: '2026-12-15T08:00:00Z', error, id, name: `${id} name`, state };
}

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function mountPanel(onCompleted = vi.fn()) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(ProvisioningPanel, { onCompleted }) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  return onCompleted;
}

function panel() {
  return document.querySelector('[data-testid="tenant-provisioning"]');
}

function button(text: string) {
  return [
    ...document.querySelectorAll<HTMLButtonElement>('[data-testid="tenant-provisioning"] button'),
  ].find((item) => item.textContent?.trim() === text);
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe('tenant provisioning panel', () => {
  it('stays hidden when no tenant is being created or has failed', async () => {
    api.list.mockResolvedValue({ items: [] });
    mountPanel();
    await flush();

    expect(api.list).toHaveBeenCalledTimes(1);
    expect(panel()).toBeNull();
  });

  it('refreshes every 3 seconds while a tenant is being created and reloads the tenants once it is built', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    api.list
      .mockResolvedValueOnce({ items: [provision('t_new', 'pending')] })
      .mockResolvedValueOnce({ items: [provision('t_new', 'running')] })
      .mockResolvedValue({ items: [] });
    const onCompleted = mountPanel();
    await vi.advanceTimersByTimeAsync(0);

    expect(panel()?.textContent).toContain('tenant.list.provisionCreating');
    expect(button('tenant.list.provisionRetry')).toBeUndefined();
    expect(button('tenant.list.provisionCancel')).toBeDefined();

    await vi.advanceTimersByTimeAsync(3000);
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(onCompleted).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(3000);
    expect(api.list).toHaveBeenCalledTimes(3);
    expect(onCompleted).toHaveBeenCalledTimes(1);
    expect(panel()).toBeNull();

    await vi.advanceTimersByTimeAsync(10_000);
    expect(api.list).toHaveBeenCalledTimes(3);
  });

  it('shows why a tenant failed and stops refreshing until it is retried', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    api.list
      .mockResolvedValueOnce({ items: [provision('t_bad', 'failed', 'domain taken')] })
      .mockResolvedValue({ items: [provision('t_bad', 'pending')] });
    api.retry.mockResolvedValue({});
    mountPanel();
    await vi.advanceTimersByTimeAsync(0);

    expect(panel()?.textContent).toContain('tenant.list.provisionFailed');
    expect(panel()?.textContent).toContain('domain taken');
    await vi.advanceTimersByTimeAsync(10_000);
    expect(api.list).toHaveBeenCalledTimes(1);

    button('tenant.list.provisionRetry')!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(api.retry).toHaveBeenCalledWith('t_bad');
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(panel()?.textContent).toContain('tenant.list.provisionCreating');
  });

  it('cancels after confirmation without treating the cancelled tenant as built', async () => {
    api.list
      .mockResolvedValueOnce({ items: [provision('t_wait', 'pending')] })
      .mockResolvedValue({ items: [] });
    api.cancel.mockResolvedValue({});
    const onCompleted = mountPanel();
    await flush();

    button('tenant.list.provisionCancel')!.click();
    await flush();
    document.querySelector<HTMLButtonElement>('.ant-modal-confirm-btns .ant-btn-primary')!.click();
    await flush();

    expect(api.cancel).toHaveBeenCalledWith('t_wait');
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(onCompleted).not.toHaveBeenCalled();
    expect(panel()).toBeNull();
  });
});
