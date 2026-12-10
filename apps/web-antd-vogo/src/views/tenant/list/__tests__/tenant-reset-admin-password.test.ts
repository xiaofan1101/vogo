import type { TenantApi } from '#/api/tenant/tenant';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import ResetAdminPassword from '../reset-admin-password.vue';

const api = vi.hoisted(() => ({ admins: vi.fn(), reset: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/tenant/tenant', () => ({
  getTenantAdminsApi: api.admins,
  resetTenantAdminPasswordApi: api.reset,
}));

const tenant = {
  contactName: 'Owner',
  contactPhone: '',
  domain: '',
  expireAt: '2027-01-01',
  id: 't_acme',
  name: 'Acme',
  packageId: 'pkg_1',
  packageName: 'Basic',
  sort: 0,
  status: 1,
} as TenantApi.Item;

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountModal() {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(ResetAdminPassword, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
        tenant,
      }),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  open.value = true;
  await flush();
  return open;
}

function query(name: string) {
  return document.querySelector<HTMLElement>(`[data-test="${name}"]`);
}

function queryButton(name: string) {
  return document.querySelector<HTMLButtonElement>(`[data-test="${name}"]`);
}

function queryInput(name: string) {
  return document.querySelector<HTMLInputElement>(`[data-test="${name}"]`);
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('platform reset of a tenant admin password', () => {
  it('lists tenant admins, resets the chosen one and shows the temporary password once', async () => {
    api.admins.mockResolvedValue({
      fallbackAll: false,
      items: [
        { isTenantAdmin: true, realName: '管理员', status: 1, userId: '9001', username: 'admin' },
      ],
    });
    api.reset.mockResolvedValue({
      mfaCleared: true,
      temporaryPassword: 'Tmp-Pass-1234567',
      userId: '9001',
      username: 'admin',
    });
    const open = await mountModal();

    expect(api.admins).toHaveBeenCalledWith('t_acme');
    expect(query('fallback-hint')).toBeNull();
    const confirm = queryButton('confirm-reset')!;
    expect(confirm.disabled).toBe(false);
    confirm.click();
    await flush();

    expect(api.reset).toHaveBeenCalledWith('t_acme', '9001', false);
    const password = queryInput('temporary-password')!;
    expect(password.value).toBe('Tmp-Pass-1234567');
    expect(password.readOnly).toBe(true);
    // 账号原来开启了二次验证：提示已一并清除，提醒对方重新开启。
    expect(query('mfa-cleared')).not.toBeNull();

    queryButton('close-result')!.click();
    await flush();
    expect(open.value).toBe(false);
    expect(document.body.textContent).not.toContain('Tmp-Pass-1234567');
  });

  // 租户把后台登录 IP 白名单设错、管理员换了网络进不了后台时，平台重置密码可以勾选一并清空名单。
  it('can clear the tenant IP allowlist together with the reset', async () => {
    api.admins.mockResolvedValue({
      fallbackAll: false,
      items: [
        { isTenantAdmin: true, realName: '管理员', status: 1, userId: '9001', username: 'admin' },
      ],
    });
    api.reset.mockResolvedValue({
      ipAllowlistCleared: true,
      mfaCleared: false,
      temporaryPassword: 'Tmp-Pass-7654321',
      userId: '9001',
      username: 'admin',
    });
    await mountModal();

    const option = query('clear-ip-allowlist')!;
    const checkbox = option.tagName === 'INPUT' ? option : option.querySelector('input')!;
    checkbox.click();
    await flush();
    queryButton('confirm-reset')!.click();
    await flush();

    expect(api.reset).toHaveBeenCalledWith('t_acme', '9001', true);
    expect(query('ip-allowlist-cleared')).not.toBeNull();
  });

  it('asks the operator to choose when the tenant has no recognizable admin', async () => {
    api.admins.mockResolvedValue({
      fallbackAll: true,
      items: [
        { isTenantAdmin: false, realName: '', status: 1, userId: '1', username: 'alice' },
        { isTenantAdmin: false, realName: '', status: 1, userId: '2', username: 'bob' },
      ],
    });
    await mountModal();

    expect(query('fallback-hint')).not.toBeNull();
    expect(queryButton('confirm-reset')!.disabled).toBe(true);
    query('candidate-2')!.querySelector('input')!.click();
    await flush();
    expect(queryButton('confirm-reset')!.disabled).toBe(false);
  });
});
