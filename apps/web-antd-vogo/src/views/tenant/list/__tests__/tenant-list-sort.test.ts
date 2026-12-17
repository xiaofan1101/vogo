import type { Slots } from 'vue';

import type { TenantApi } from '#/api/tenant/tenant';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import TenantManagement from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn(), batchStatus: vi.fn(), canBatch: true }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => !codes.includes('tenant:batch-status') || api.canBatch,
  }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, args?: { names: string; count: number }) => {
    if (key === 'core.list.separator') return '、';
    if (key === 'operations.common.selectionSummary') return `${args?.names} 等 ${args?.count} 个`;
    return key;
  },
}));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/api/tenant/package', () => ({
  getTenantPackageListApi: async () => ({ items: [], total: 0 }),
}));
vi.mock('#/api/tenant/tenant', () => ({
  getTenantListApi: api.list,
  batchSetTenantStatusApi: api.batchStatus,
  getTenantRenewRecordsApi: vi.fn(),
  renewTenantApi: vi.fn(),
  setTenantStatusApi: vi.fn(),
}));
// 声明事件，免得 @change 落到根元素上，被页面里冒泡上来的原生 change 事件触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [slots.search?.(), slots.batch?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('../../detail/index.vue', () => ({ default: { render: () => null } }));
vi.mock('../edit.vue', () => ({ default: { render: () => null } }));
vi.mock('../provisioning-panel.vue', () => ({ default: { render: () => null } }));
vi.mock('../purged-tenants.vue', () => ({ default: { render: () => null } }));
vi.mock('../reset-admin-password.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(TenantManagement) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function tenant(id: string, name: string, sort: number): TenantApi.Item {
  return {
    contactName: '',
    contactPhone: '',
    createdAt: '',
    createdBy: '',
    createdByName: '',
    domain: '',
    expireAt: '2099-01-01T00:00:00Z',
    id,
    maintenance: false,
    maintenanceStartedAt: '',
    maintenanceStartedByName: '',
    archiveState: '',
    archiveError: '',
    taskRunning: false,
    name,
    packageId: '',
    packageName: '',
    sort,
    status: 1,
    updatedAt: '',
    updatedBy: '',
    updatedByName: '',
  };
}

function columnTexts(title: string) {
  const headers = [...document.querySelectorAll('.ant-table-thead th')].map((cell) =>
    cell.textContent?.trim(),
  );
  expect(headers).toContain(title);
  return [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')].map((row) =>
    row.children[headers.indexOf(title)]?.textContent?.trim(),
  );
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  api.canBatch = true;
  vi.clearAllMocks();
});

describe('tenant columns', () => {
  it('separates the contact fields and the three independent tenant states', async () => {
    api.list.mockResolvedValue({
      items: [
        {
          ...tenant('t_alpha', '甲租户', 5),
          contactName: '联系人甲',
          contactPhone: '13800001234',
          maintenance: true,
          archiveState: 'ready',
        },
      ],
      total: 1,
    });
    await mountPage();
    expect(columnTexts('tenant.list.contactName')).toEqual(['联系人甲']);
    expect(columnTexts('tenant.list.contactPhone')).toEqual(['13800001234']);
    expect(columnTexts('tenant.common.status')).toEqual(['tenant.common.enabled']);
    expect(columnTexts('listColumns.maintenance')).toEqual(['tenant.maintenance.tag']);
    expect(columnTexts('listColumns.archiveState')).toEqual(['tenant.deletion.archived']);
  });

  it('shows the sort returned for each tenant', async () => {
    api.list.mockResolvedValue({
      items: [tenant('t_alpha', '甲租户', 5), tenant('t_beta', '乙租户', 20)],
      total: 2,
    });
    await mountPage();

    expect(columnTexts('tenant.common.sort')).toEqual(['5', '20']);
  });
});

describe('租户批量状态', () => {
  it('跨页勾选保留记录，确认只展示前三个名称和总数，提交完整 ID', async () => {
    const names = ['甲', '乙', '丙', '丁', '戊'];
    const items = names.map((name, index) => tenant(`t_${index}`, `${name}公司`, index));
    api.list.mockImplementation(async ({ page }: { page: number }) => ({
      items: page === 1 ? items.slice(0, 3) : items.slice(3),
      total: 12,
    }));
    api.batchStatus.mockResolvedValue(undefined);
    await mountPage();
    const toggleAll = () =>
      document.querySelector<HTMLInputElement>('.ant-table-thead .ant-checkbox-input')!.click();
    toggleAll();
    await flush();
    document.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    await flush();
    toggleAll();
    await flush();
    const disable = [...document.querySelectorAll('button')].find((el) =>
      el.textContent?.includes('operations.common.batchDisable'),
    )!;
    disable.click();
    await vi.waitFor(() =>
      expect(document.querySelector('.ant-popover')?.textContent).toContain(
        '甲公司、乙公司、丙公司 等 5 个',
      ),
    );
    expect(document.querySelector('.ant-popover')?.textContent).not.toContain('丁公司');
    document.querySelector<HTMLButtonElement>('.ant-popover .ant-btn-primary')!.click();
    await flush();
    expect(api.batchStatus).toHaveBeenCalledExactlyOnceWith(
      items.map((item) => item.id),
      2,
    );
  });

  it('keeps detail, edit and renewal visible and places administrator reset inside More', async () => {
    api.list.mockResolvedValue({ items: [tenant('t_a', '甲公司', 1)], total: 1 });
    await mountPage();
    const actions = document.querySelector('.ant-table-row .table-row-actions')!;
    expect(
      [...actions.querySelectorAll('button')].map((button) => button.textContent?.trim()),
    ).toEqual(['tenant.list.detail', 'tenant.common.edit', 'tenant.list.renew', 'common.more']);
    actions.querySelector<HTMLButtonElement>('[aria-haspopup=menu]')!.click();
    await flush();
    const entries = [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')];
    expect(entries.map((entry) => entry.textContent?.trim())).toContain(
      'system.texts.resetPassword',
    );
    expect(entries.at(-1)?.textContent?.trim()).toBe('tenant.common.disabled');
  });

  it('未授权时不显示勾选和操作', async () => {
    api.canBatch = false;
    api.list.mockResolvedValue({ items: [tenant('t_a', '甲租户', 1)], total: 1 });
    await mountPage();
    expect(document.querySelector('.ant-table-selection-column')).toBeNull();
    expect(document.body.textContent).not.toContain('operations.common.batchDisable');
  });
  it('跳过平台、到期及宽限期租户，只在确认后一次提交所选租户并清空勾选', async () => {
    const items = [
      tenant('default', '平台', 1),
      { ...tenant('past', '已过期', 2), expireAt: '2000-01-01T00:00:00Z' },
      { ...tenant('expired', '过期状态', 3), status: 3 },
      { ...tenant('grace', '宽限中', 4), status: 4 },
      tenant('t_a', '甲租户', 5),
      tenant('t_b', '乙租户', 6),
    ];
    api.list.mockResolvedValue({ items, total: items.length });
    api.batchStatus.mockResolvedValue(undefined);
    await mountPage();
    const checks = () => [
      ...document.querySelectorAll<HTMLInputElement>('.ant-table-tbody input[type=checkbox]'),
    ];
    expect(checks().map((el) => el.disabled)).toEqual([true, true, true, true, false, false]);
    const button = (label: string) =>
      [...document.querySelectorAll('button')].find((el) => el.textContent?.includes(label))!;
    const disable = button('operations.common.batchDisable');
    expect(disable.disabled).toBe(true);
    document.querySelector<HTMLInputElement>('.ant-table-thead .ant-checkbox-input')!.click();
    await flush();
    expect(checks().map((el) => el.checked)).toEqual([false, false, false, false, true, true]);
    expect(button('operations.common.batchEnable').disabled).toBe(true);
    expect(button('operations.common.batchDisable').disabled).toBe(false);
    button('operations.common.batchDisable').click();
    await flush();
    expect(api.batchStatus).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(document.querySelector('.ant-popover')).toBeTruthy());
    const popup = document.querySelector<HTMLElement>('.ant-popover')!;
    expect(popup.textContent).toContain('甲租户、乙租户');
    popup.querySelector<HTMLButtonElement>('.ant-btn-primary')!.click();
    await flush();
    expect(api.batchStatus).toHaveBeenCalledExactlyOnceWith(['t_a', 't_b'], 2);
    expect(checks().some((el) => el.checked)).toBe(false);
  });
});
