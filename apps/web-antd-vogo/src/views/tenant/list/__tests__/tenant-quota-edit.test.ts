import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import TenantEdit from '../edit.vue';

const api = vi.hoisted(() => ({
  canEditQuota: true,
  detail: vi.fn(),
  edit: vi.fn(),
  editQuota: vi.fn(),
  packageDetail: vi.fn(),
  packageList: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({ hasAccessByCodes: () => api.canEditQuota }),
}));
vi.mock('#/api/tenant/package', () => ({
  getTenantPackageDetailApi: api.packageDetail,
  getTenantPackageListApi: api.packageList,
}));
vi.mock('#/api/tenant/tenant', () => ({
  createTenantApi: api.edit,
  updateTenantApi: api.edit,
  updateTenantQuotaApi: api.editQuota,
  getTenantDetailApi: api.detail,
  TENANT_RATE_LIMIT_SCALE: { default: 10, key: 'rate_limit_scale', max: 1000, min: 1 },
}));

const record = {
  contactName: 'Owner',
  contactPhone: '',
  domain: '',
  expireAt: '2027-01-01',
  id: 't_large',
  name: 'Large tenant',
  packageId: 'pkg_1',
  status: 1,
};

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountAndSave(editing?: typeof record) {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(TenantEdit, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
        record: editing as never,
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
  document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
  await flush();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  api.canEditQuota = true;
});

describe('tenant quota editing', () => {
  it('keeps the current overrides, including the rate limit scale, when saving a tenant', async () => {
    api.packageList.mockResolvedValue({ items: [{ id: 'pkg_1', name: 'Standard' }] });
    api.packageDetail.mockResolvedValue({ maxStorage: 0, maxUsers: 20 });
    api.detail.mockResolvedValue({
      quotas: [
        { key: 'max_users', overrideValue: null, packageValue: 20 },
        { key: 'max_storage', overrideValue: 2048, packageValue: 0 },
        { key: 'rate_limit_scale', overrideValue: 50, packageValue: 10 },
      ],
    });
    api.edit.mockResolvedValue({});
    api.editQuota.mockResolvedValue({});

    await mountAndSave(record);

    expect(api.detail).toHaveBeenCalledWith('t_large');
    expect(api.edit).toHaveBeenCalled();
    expect(api.editQuota).toHaveBeenCalledWith('t_large', [
      { key: 'max_users', value: null },
      { key: 'max_storage', value: 2048 },
      { key: 'rate_limit_scale', value: 50 },
    ]);
  });

  it('does not save over details it could not load', async () => {
    api.packageList.mockResolvedValue({ items: [] });
    api.packageDetail.mockResolvedValue({ maxStorage: 0, maxUsers: 0 });
    api.detail.mockRejectedValue(new Error('network'));
    api.edit.mockResolvedValue({});

    await mountAndSave(record);

    expect(api.edit).not.toHaveBeenCalled();
    expect(api.editQuota).not.toHaveBeenCalled();
  });

  it('keeps the contact email, grace days and remark that the list row does not carry', async () => {
    api.packageList.mockResolvedValue({ items: [{ id: 'pkg_1', name: 'Standard' }] });
    api.packageDetail.mockResolvedValue({ maxStorage: 0, maxUsers: 20 });
    api.detail.mockResolvedValue({
      contactEmail: 'owner@example.com',
      graceDays: 15,
      quotas: [],
      remark: 'VIP',
    });
    api.edit.mockResolvedValue({});

    await mountAndSave(record);

    expect(api.edit).toHaveBeenCalledWith(
      expect.objectContaining({ contactEmail: 'owner@example.com', graceDays: 15, remark: 'VIP' }),
    );
  });

  it('leaves quotas alone without the quota permission', async () => {
    api.canEditQuota = false;
    api.packageList.mockResolvedValue({ items: [] });
    api.packageDetail.mockResolvedValue({ maxStorage: 0, maxUsers: 0 });
    api.detail.mockResolvedValue({ contactEmail: '', graceDays: 7, quotas: [], remark: '' });
    api.edit.mockResolvedValue({});

    await mountAndSave(record);

    expect(api.edit).toHaveBeenCalled();
    expect(api.editQuota).not.toHaveBeenCalled();
  });
});
