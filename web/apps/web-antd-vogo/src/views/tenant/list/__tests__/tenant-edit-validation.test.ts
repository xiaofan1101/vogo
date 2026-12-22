import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import TenantEdit from '../edit.vue';

const api = vi.hoisted(() => ({ edit: vi.fn(), editQuota: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/api/tenant/package', () => ({
  getTenantPackageDetailApi: vi.fn().mockResolvedValue({ maxStorage: 0, maxUsers: 0 }),
  getTenantPackageListApi: vi.fn().mockResolvedValue({ items: [] }),
}));
vi.mock('#/api/tenant/tenant', () => ({
  createTenantApi: api.edit,
  updateTenantApi: api.edit,
  updateTenantQuotaApi: api.editQuota,
  getTenantDetailApi: vi.fn(),
  TENANT_RATE_LIMIT_SCALE: { default: 10, key: 'rate_limit_scale', max: 1000, min: 1 },
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountNewTenant() {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(TenantEdit, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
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
}

// 收集测试期间没有被处理的 Promise 错误。
function collectUnhandledRejections() {
  const reasons: unknown[] = [];
  const collect = (reason: unknown) => reasons.push(reason);
  process.on('unhandledRejection', collect);
  cleanup.push(() => process.off('unhandledRejection', collect));
  return reasons;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('tenant edit validation', () => {
  it('stops at form validation without saving or leaving an unhandled error', async () => {
    const unhandled = collectUnhandledRejections();
    await mountNewTenant();

    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();

    const errors = [...document.querySelectorAll('.ant-drawer .ant-form-item-explain-error')];
    expect(errors.map((error) => error.textContent?.trim())).toContain('tenant.list.validateName');
    expect(unhandled).toEqual([]);
    expect(api.edit).not.toHaveBeenCalled();
    expect(api.editQuota).not.toHaveBeenCalled();
    expect(document.querySelector('.ant-drawer-footer .ant-btn-loading')).toBeNull();
  });
});
