import type { Slots } from 'vue';

import type { TenantApi } from '#/api/tenant/tenant';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import TenantManagement from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/api/tenant/package', () => ({
  getTenantPackageListApi: async () => ({ items: [], total: 0 }),
}));
vi.mock('#/api/tenant/tenant', () => ({
  getTenantListApi: api.list,
  getTenantRenewRecordsApi: vi.fn(),
  renewTenantApi: vi.fn(),
  setTenantStatusApi: vi.fn(),
}));
// 声明事件，免得 @change 落到根元素上，被页面里冒泡上来的原生 change 事件触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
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
    expireAt: '2027-01-01',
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
  vi.clearAllMocks();
});

describe('tenant list sort', () => {
  it('shows the sort returned for each tenant', async () => {
    api.list.mockResolvedValue({
      items: [tenant('t_alpha', '甲租户', 5), tenant('t_beta', '乙租户', 20)],
      total: 2,
    });
    await mountPage();

    expect(columnTexts('tenant.common.sort')).toEqual(['5', '20']);
  });
});
