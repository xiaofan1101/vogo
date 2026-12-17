import type { Slots } from 'vue';

import type { TenantApi } from '#/api/tenant/tenant';

import { createApp, h, nextTick } from 'vue';

import { setCurrentTimezone } from '@vben/utils';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import TenantManagement from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${Object.values(params).join(',')}` : key,
}));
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
    await Promise.resolve();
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

function tenant(id: string, expireAt: string): TenantApi.Item {
  return {
    contactName: '',
    contactPhone: '',
    createdAt: '',
    createdBy: '',
    createdByName: '',
    domain: '',
    expireAt,
    id,
    maintenance: false,
    maintenanceStartedAt: '',
    maintenanceStartedByName: '',
    archiveState: '',
    archiveError: '',
    taskRunning: false,
    name: id,
    packageId: '',
    packageName: '',
    sort: 0,
    status: 1,
    updatedAt: '',
    updatedBy: '',
    updatedByName: '',
  };
}

/** 到期时间列里到期提示的文字（没有提示时为空）。 */
function expiryHints() {
  const headers = [...document.querySelectorAll('.ant-table-thead th')].map((cell) =>
    cell.textContent?.trim(),
  );
  const column = headers.indexOf('tenant.list.expireAt');
  expect(column).toBeGreaterThanOrEqual(0);
  return [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')].map(
    (row) => row.children[column]?.querySelector('.text-xs')?.textContent?.trim() ?? '',
  );
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.useRealTimers();
  vi.clearAllMocks();
  setCurrentTimezone();
});

describe('tenant remaining days', () => {
  it('counts the days left from the UTC RFC 3339 expire time the backend returns', async () => {
    // 剩余天数是两个时刻之差，与界面时区、浏览器时区无关；选一个几乎不会是本机时区的界面时区。
    setCurrentTimezone('Pacific/Kiritimati');
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-09T03:30:47Z'));
    api.list.mockResolvedValue({
      items: [
        tenant('soon', '2026-12-12T02:30:47Z'),
        tenant('expired', '2026-12-07T03:30:47Z'),
        tenant('later', '2027-01-09T03:30:47Z'),
        tenant('forever', ''),
      ],
      total: 4,
    });
    await mountPage();

    expect(expiryHints()).toEqual([
      'tenant.list.daysRemaining:3',
      'tenant.list.daysExpired:2',
      '',
      '',
    ]);
  });
});
