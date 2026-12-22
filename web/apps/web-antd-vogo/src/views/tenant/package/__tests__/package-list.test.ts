import { createApp, nextTick, ref } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { registerAntdComponents } from '#/adapter/antd-components';

import PackageList from '../index.vue';

const api = vi.hoisted(() => ({
  deleted: vi.fn(),
  list: vi.fn(),
  preview: vi.fn(),
  sync: vi.fn(),
}));
const permissions = new Set<string>();
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => permissions.has(code)),
  }),
}));
vi.mock('#/api/tenant/package', () => ({
  getTenantPackageListApi: api.list,
  previewTenantPackageSyncApi: api.preview,
  syncTenantPackageApi: api.sync,
  setTenantPackageStatusApi: vi.fn(),
  deleteTenantPackageApi: vi.fn(),
}));
vi.mock('#/api/system/deleted-data', () => ({
  getDeletedDataListApi: api.deleted,
  previewDeletedDataApi: vi.fn(),
  purgeDeletedDataApi: vi.fn(),
  restoreDeletedDataApi: vi.fn(),
}));
vi.mock('#/api/core/table-export', () => ({ exportTableFileApi: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({ getDictOptionsApi: async () => ({ items: {} }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({
    resource: ref('tenant:package'),
    canView: () => true,
    canEdit: () => true,
  }),
}));
vi.mock('../edit.vue', () => ({ default: { render: () => null } }));

let unmount: () => void;
async function mount(actions: string[]) {
  for (const action of actions) permissions.add(`tenant:package:${action}`);
  api.list.mockResolvedValue({
    items: [{ id: '42', name: 'Starter', code: 'starter', status: 1, monthlyPriceCents: 9900 }],
    total: 23,
  });
  api.preview.mockResolvedValue({ tenantCount: 3, menuCount: 4 });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(PackageList);
  registerAntdComponents(app);
  app.directive('access', {
    mounted(element, binding) {
      if (!permissions.has(binding.value)) element.remove();
    },
  });
  unmount = () => app.unmount();
  app.mount(host);
  await vi.waitFor(() => expect(host.querySelector('.ant-table-row')).toBeTruthy());
  return host;
}

function button(root: ParentNode, key: string) {
  return [...root.querySelectorAll('button')].find((el) => el.textContent?.trim() === key);
}

afterEach(() => {
  unmount();
  document.body.replaceChildren();
  permissions.clear();
  vi.clearAllMocks();
});

describe('package list', () => {
  it('ignores a late response after a second page change', async () => {
    const host = await mount(['edit']);
    const page = (name: string) => ({
      items: [{ id: name, name, code: name, status: 1, monthlyPriceCents: 100 }],
      total: 23,
    });
    let finish!: (v: ReturnType<typeof page>) => void;
    api.list
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            finish = resolve;
          }),
      )
      .mockResolvedValueOnce(page('latest'));
    host.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    await vi.waitFor(() => expect(api.list).toHaveBeenCalledTimes(2));
    host.querySelector<HTMLElement>('.ant-pagination-item-3')!.click();
    await vi.waitFor(() => expect(host.querySelector('tbody')?.textContent).toContain('latest'));
    finish(page('stale'));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(host.querySelector('tbody')?.textContent).toContain('latest');
  });
  it('separates page, query and table actions and refreshes the submitted page without applying edits', async () => {
    const host = await mount(['edit', 'delete', 'sync-preview', 'deleted:list']);
    const header = host.querySelector('header')!;
    expect(button(header, 'tenant.package.new')).toBeDefined();
    expect(button(header, 'deleted-data.open')).toBeDefined();
    const form = host.querySelector('form')!;
    const batch = () => button(host, 'operations.common.batchEnable')!;
    expect(batch().disabled).toBe(true);
    expect(form.contains(batch())).toBe(false);
    const name = form.querySelector<HTMLInputElement>(
      'input[placeholder="tenant.package.validateName"]',
    )!;
    name.value = 'Starter';
    name.dispatchEvent(new Event('input', { bubbles: true }));
    button(form, 'common.search')!.click();
    await vi.waitFor(() =>
      expect(api.list).toHaveBeenLastCalledWith(
        expect.objectContaining({ name: 'Starter', page: 1 }),
      ),
    );
    host.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    await vi.waitFor(() =>
      expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2 })),
    );
    const checkbox = () => host.querySelector<HTMLInputElement>('tbody input[type=checkbox]')!;
    checkbox().click();
    name.value = 'Draft';
    name.dispatchEvent(new Event('input', { bubbles: true }));
    await vi.waitFor(() => expect(batch().disabled).toBe(false));
    await vi.waitFor(() => expect(button(host, 'operations.common.export')).toBeDefined());
    api.deleted.mockResolvedValue({ viewMode: 'inline', items: [], total: 0 });
    button(header, 'deleted-data.open')!.click();
    await vi.waitFor(() => expect(button(header, 'deleted-data.back')).toBeDefined());
    button(header, 'deleted-data.back')!.click();
    await nextTick();
    expect(api.list).toHaveBeenCalledTimes(3);
    expect(name.isConnected).toBe(true);
    expect(name.value).toBe('Draft');
    expect(checkbox().checked).toBe(false);
    button(form, 'common.refresh')!.click();
    await vi.waitFor(() => expect(api.list).toHaveBeenCalledTimes(4));
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({ name: 'Starter', page: 2, pageSize: 10 }),
    );
    await nextTick();
    expect(name.value).toBe('Draft');
    expect(checkbox().checked).toBe(false);
    expect(batch().disabled).toBe(true);
    await vi.waitFor(() => expect(button(host, 'operations.common.export')).toBeDefined());
    button(form, 'common.reset')!.click();
    await vi.waitFor(() =>
      expect(api.list).toHaveBeenLastCalledWith(
        expect.objectContaining({ name: undefined, page: 1 }),
      ),
    );
    expect(name.value).toBe('');
    const row = host.querySelector('tbody')!;
    expect(button(row, 'common.more')).toBeUndefined();
    expect(button(row, 'tenant.package.sync')).toBeDefined();
    expect(button(row, 'tenant.common.delete')).toBeDefined();
  });

  it('keeps the deleted view query independent and resets it to the first page', async () => {
    api.deleted.mockResolvedValue({ viewMode: 'inline', items: [], total: 0 });
    const host = await mount(['deleted:list']);
    button(host, 'deleted-data.open')!.click();
    const waitForResults = async (count: number) => {
      await vi.waitFor(() => expect(api.deleted).toHaveBeenCalledTimes(count));
      await nextTick();
      await vi.waitFor(() => expect(button(host, 'common.refresh')?.disabled).toBe(false));
    };
    await waitForResults(1);
    const field = host.querySelector<HTMLInputElement>('input[aria-label="deleted-data.search"]')!;
    field.value = 'old';
    field.dispatchEvent(new Event('input', { bubbles: true }));
    button(host, 'common.search')!.click();
    await waitForResults(2);
    expect(api.deleted).toHaveBeenLastCalledWith(expect.objectContaining({ keyword: 'old' }));
    field.value = 'draft';
    field.dispatchEvent(new Event('input', { bubbles: true }));
    button(host, 'common.refresh')!.click();
    await waitForResults(3);
    expect(api.deleted).toHaveBeenLastCalledWith(
      expect.objectContaining({ keyword: 'old', resource: 'tenant:package' }),
    );
    expect(field.value).toBe('draft');
    button(host, 'common.reset')!.click();
    await waitForResults(4);
    expect(api.deleted).toHaveBeenLastCalledWith(expect.objectContaining({ keyword: '', page: 1 }));
    expect(field.value).toBe('');
  });

  it('allows a sync preview without granting edit, delete or sync confirmation', async () => {
    const host = await mount(['sync-preview']);
    expect(button(host, 'tenant.package.new')).toBeUndefined();
    expect(button(host, 'tenant.common.edit')).toBeUndefined();
    expect(button(host, 'tenant.common.delete')).toBeUndefined();
    expect(button(host, 'common.more')).toBeUndefined();
    button(host, 'tenant.package.sync')!.click();
    await vi.waitFor(() => expect(document.querySelector('.ant-modal-footer')).toBeTruthy());
    expect(api.preview).toHaveBeenCalledWith('42');
    expect(button(document, 'tenant.common.confirm')).toBeUndefined();
    expect(api.sync).not.toHaveBeenCalled();
  });
});
