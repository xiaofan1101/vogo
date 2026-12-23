import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import TenantDetail from '../index.vue';

const api = vi.hoisted(() => ({ activities: vi.fn(), detail: vi.fn(), status: vi.fn() }));
const granted = ref<string[]>([]);

vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => granted.value.includes(code)),
  }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${Object.values(params).join(',')}` : key,
}));
vi.mock('#/api/tenant/tenant', () => ({
  getTenantDetailApi: api.detail,
  setTenantStatusApi: api.status,
  TENANT_RATE_LIMIT_SCALE: { key: 'admin_rate_limit_scale' },
}));
vi.mock('#/api/system/oper-log', () => ({ getTenantActivitiesApi: api.activities }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function openDetail() {
  const host = document.createElement('div');
  document.body.append(host);
  // 和租户列表一样：组件先挂着，点「详情」时才打开。
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(TenantDetail, {
        open: open.value,
        tenantId: 'acme',
        'onUpdate:open': (value: boolean) => (open.value = value),
      }),
  });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  open.value = true;
  await flush();
}

function activityTexts() {
  // 每条记录：动作、时间、操作人三段文字，按显示顺序用空格连起来。
  return [...document.querySelectorAll('[data-test="tenant-activity"]')].map((item) =>
    [...item.querySelectorAll('span, div:not(:has(*))')]
      .map((part) => part.textContent?.trim())
      .filter(Boolean)
      .join(' '),
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  granted.value = [];
  api.detail.mockResolvedValue({
    id: 'acme',
    name: 'Acme',
    packageName: '',
    contactName: '',
    contactPhone: '',
    domain: '',
    expireAt: '',
    status: 1,
    createdAt: '2026-12-01 09:00:00',
    quotas: [],
  });
  api.activities.mockResolvedValue({
    items: [
      {
        id: '3',
        targetType: 'tenant_backup',
        action: 'export',
        username: 'ops',
        createdAt: '2026-12-06 10:00:00',
      },
      {
        id: '2',
        targetType: 'tenant',
        action: 'reset-admin-password',
        username: 'admin',
        createdAt: '2026-12-05 10:00:00',
      },
      {
        id: '1',
        targetType: 'tenant',
        action: 'merge',
        username: '',
        createdAt: '2026-12-04 10:00:00',
      },
    ],
  });
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
});

describe('tenant detail status', () => {
  // 停用会让整个租户都进不来，点一下不能直接生效。
  it('asks before disabling the tenant and enables it directly', async () => {
    api.status.mockResolvedValue({});
    const button = (text: string) =>
      [...document.querySelectorAll<HTMLButtonElement>('button')].find(
        (item) => item.textContent?.replaceAll(/\s/g, '') === text,
      )!;
    await openDetail();
    button('tenant.common.disabled').click();
    await flush();
    expect(api.status).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain('tenant.list.disableConfirm');

    document.querySelector<HTMLButtonElement>('.ant-modal-confirm .ant-btn-dangerous')!.click();
    await flush();
    expect(api.status).toHaveBeenCalledWith('acme', 2);

    button('tenant.common.enabled').click();
    await flush();
    expect(api.status).toHaveBeenLastCalledWith('acme', 1);
  });
});

describe('tenant detail recent activities', () => {
  it('lists what the platform did to the tenant, newest first, for operation log viewers', async () => {
    granted.value = ['security:oper-log:list'];
    await openDetail();

    expect(api.activities).toHaveBeenCalledWith('acme');
    expect(activityTexts()).toEqual([
      'tenant.detail.activityActions.backupExport 2026-12-06 10:00:00 core.text.labelValue:tenant.detail.operator,ops',
      'tenant.detail.activityActions.resetAdminPassword 2026-12-05 10:00:00 core.text.labelValue:tenant.detail.operator,admin',
      // 新出现的动作还没有文字时，原样显示编码，不把记录藏起来。
      'tenant.merge 2026-12-04 10:00:00 core.text.labelValue:tenant.detail.operator,—',
    ]);
  });

  it('says so when the tenant has no recorded activity', async () => {
    granted.value = ['security:oper-log:list'];
    api.activities.mockResolvedValue({ items: [] });
    await openDetail();

    expect(document.body.textContent).toContain('tenant.detail.noActivity');
  });

  it('hides the section and does not request operation logs without the operation log permission', async () => {
    await openDetail();

    expect(api.activities).not.toHaveBeenCalled();
    expect(document.body.textContent).not.toContain('tenant.detail.recentActivity');
  });
});
