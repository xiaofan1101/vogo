import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import TenantEdit from '../edit.vue';

const api = vi.hoisted(() => ({ create: vi.fn(), update: vi.fn(), editQuota: vi.fn() }));
// 应用里 ant-design-vue 用的是 es 版；vitest 加载的是 CommonJS 版（lib），选择器读的是 lib 里那份 dayjs 配置。
vi.mock(
  'ant-design-vue/es/vc-picker/generate/dayjs',
  () => import('ant-design-vue/lib/vc-picker/generate/dayjs'),
);
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/api/tenant/package', () => ({
  getTenantPackageDetailApi: vi.fn().mockResolvedValue({ maxStorage: 0, maxUsers: 0 }),
  getTenantPackageListApi: vi.fn().mockResolvedValue({
    items: [{ id: 'pkg_1', name: 'Basic', status: 1 }],
  }),
}));
vi.mock('#/api/tenant/tenant', () => ({
  createTenantApi: api.create,
  updateTenantApi: api.update,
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

async function mountNewTenant(reprovision?: { archivedAt: string; id: string; name: string }) {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(TenantEdit, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
        reprovision,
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

function input(placeholder: string) {
  return document.querySelector<HTMLInputElement>(
    `.ant-drawer input[placeholder="${placeholder}"]`,
  )!;
}

async function type(placeholder: string, value: string) {
  const target = input(placeholder);
  target.value = value;
  target.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

async function fillNewTenant(name = 'Acme') {
  if (name) await type('tenant.list.validateName', name);
  await type('tenant.list.validateContact', 'Alice');
  document
    .querySelector<HTMLElement>('.ant-drawer .ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
    .find((option) => option.textContent?.includes('Basic'))!
    .click();
  await flush();
  input('tenant.list.validateExpireAt').dispatchEvent(
    new MouseEvent('mousedown', { bubbles: true }),
  );
  await flush();
  document
    .querySelector<HTMLElement>('.ant-picker-cell[title="2026-12-31"] .ant-picker-cell-inner')!
    .click();
  await flush();
  document.querySelector<HTMLButtonElement>('.ant-picker-ok button')?.click();
  await flush();
}

function tabTitles() {
  return [...document.querySelectorAll('.ant-drawer .ant-tabs-tab')].map((tab) =>
    tab.textContent?.trim(),
  );
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  vi.useRealTimers();
});

// 打开配额页，给第一项（最大用户数）填自定义值。
async function setFirstQuota(value: string) {
  [...document.querySelectorAll<HTMLElement>('.ant-drawer .ant-tabs-tab')]
    .find((tab) => tab.textContent?.trim() === 'tenant.list.quotaSettings')!
    .click();
  await flush();
  const row = document.querySelector(
    '.ant-drawer .ant-tabs-tabpane-active .ant-table-tbody tr.ant-table-row',
  )!;
  row.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
  await flush();
  const number = row.querySelector<HTMLInputElement>('.ant-input-number-input')!;
  number.value = value;
  number.dispatchEvent(new Event('input', { bubbles: true }));
  number.dispatchEvent(new Event('blur', { bubbles: true }));
  await flush();
}

describe('creating a tenant', () => {
  it('sends the filled quotas with the create request and says the tenant is created in the background', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 11, 9, 10, 15, 30));
    api.create.mockResolvedValue({
      adminPassword: 'Init-Pass-123',
      id: 't_acme',
      provisioning: true,
    });
    await mountNewTenant();

    expect(tabTitles()).toContain('tenant.list.quotaSettings');
    await fillNewTenant();
    await setFirstQuota('50');
    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();

    // 租户在后台建好前还不存在，配额随新增请求一起提交，不另调配额接口；没填的项不发。
    expect(api.create).toHaveBeenCalledOnce();
    expect(api.create.mock.calls[0]![0]).not.toHaveProperty('id');
    expect(api.update).not.toHaveBeenCalled();
    expect(api.create.mock.calls[0]![0]).toMatchObject({
      quotas: [{ key: 'max_users', value: 50 }],
    });
    expect(api.editQuota).not.toHaveBeenCalled();
    const dialog = document.querySelector('.ant-modal-confirm')?.textContent ?? '';
    expect(dialog).toContain('tenant.list.createQueued');
    expect(dialog).toContain('tenant.list.createdAdminPassword');
    expect(dialog).toContain('tenant.list.createdInBackground');
  });

  it('sends no quota overrides when none are filled', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 11, 9, 10, 15, 30));
    api.create.mockResolvedValue({
      adminPassword: 'Init-Pass-123',
      id: 't_acme',
      provisioning: true,
    });
    await mountNewTenant();
    await fillNewTenant();
    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();

    expect(api.create.mock.calls[0]![0]).toMatchObject({ quotas: [] });
    expect(api.editQuota).not.toHaveBeenCalled();
  });

  it('reactivates a purged tenant with its original ID locked and its name prefilled', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 11, 9, 10, 15, 30));
    api.update.mockResolvedValue({
      adminPassword: 'Init-Pass-123',
      id: 't_old',
      provisioning: true,
    });
    await mountNewTenant({ archivedAt: '2026-10-01T00:00:00Z', id: 't_old', name: 'Old tenant' });

    expect(document.querySelector('.ant-drawer-title')?.textContent).toContain(
      'tenant.list.reprovisionTitle',
    );
    expect(document.querySelector('.ant-drawer')?.textContent).toContain(
      'tenant.list.reprovisionHint',
    );
    // 原租户号只读显示、可以复制，不能改。
    const id = document.querySelector('[data-field="tenant-id"]');
    expect(id?.textContent).toContain('t_old');
    expect(id?.querySelector('.ant-typography-copy')).not.toBeNull();
    expect(id?.querySelector('input')).toBeNull();
    expect(input('tenant.list.validateName').value).toBe('Old tenant');
    await fillNewTenant('');
    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();

    expect(api.update).toHaveBeenCalledOnce();
    expect(api.create).not.toHaveBeenCalled();
    expect(api.update.mock.calls[0]![0]).toMatchObject({
      id: 't_old',
      name: 'Old tenant',
      reprovision: true,
    });
  });

  it('does not ask for reactivation on an ordinary create', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 11, 9, 10, 15, 30));
    api.create.mockResolvedValue({
      adminPassword: 'Init-Pass-123',
      id: 't_acme',
      provisioning: true,
    });
    await mountNewTenant();
    // 新增时租户号由系统生成：不显示租户号，也不提交。
    expect(document.querySelector('[data-field="tenant-id"]')).toBeNull();
    await fillNewTenant();
    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();

    expect(api.create.mock.calls[0]![0]).not.toHaveProperty('reprovision', true);
    expect(api.create.mock.calls[0]![0]).not.toHaveProperty('id');
  });
});
