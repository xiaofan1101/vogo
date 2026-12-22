import { createApp, h, nextTick, ref } from 'vue';

import { setCurrentTimezone } from '@vben/utils';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { setupDatePickerTimezone } from '#/adapter/date-picker-timezone';

import TenantEdit from '../edit.vue';

const api = vi.hoisted(() => ({ edit: vi.fn(), editQuota: vi.fn() }));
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
  createTenantApi: api.edit,
  updateTenantApi: api.edit,
  updateTenantQuotaApi: api.editQuota,
  getTenantDetailApi: vi.fn().mockResolvedValue({
    contactEmail: '',
    graceDays: 0,
    quotas: [],
    remark: '',
  }),
  getTenantQuotaApi: vi.fn().mockResolvedValue([]),
  TENANT_RATE_LIMIT_SCALE: { default: 10, key: 'rate_limit_scale', max: 1000, min: 1 },
}));

const RFC3339_WITH_OFFSET = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-]\d{2}:\d{2})$/;
const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountTenant(record?: Record<string, unknown>) {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(TenantEdit, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
        record: record as never,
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

afterEach(() => {
  setCurrentTimezone();
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  vi.useRealTimers();
});

describe('tenant expire time', () => {
  it('creates a tenant expiring at the end of the picked day with its time zone offset', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 11, 9, 10, 15, 30));
    api.edit.mockResolvedValue({ id: 'acme' });
    await mountTenant();
    await type('tenant.list.validateName', 'Acme');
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
    const shown = input('tenant.list.validateExpireAt').value;
    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();

    // 到期时间是一个时刻：只发日期时后端按 UTC 零点保存，其他时区显示成前一天或当天上午。
    expect(shown).toBe('2026-12-31 23:59:59');
    expect(api.edit).toHaveBeenCalledOnce();
    const { expireAt } = api.edit.mock.calls[0]![0] as { expireAt: string };
    expect(expireAt).toMatch(RFC3339_WITH_OFFSET);
    expect(dayjs(expireAt).format('YYYY-MM-DD HH:mm:ss')).toBe(shown);
  });

  it('defaults the expire time to the end of the picked day in the interface time zone', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 11, 9, 10, 15, 30));
    // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
    setCurrentTimezone('Pacific/Kiritimati');
    setupDatePickerTimezone();
    api.edit.mockResolvedValue({ id: 'acme' });
    await mountTenant();
    await type('tenant.list.validateName', 'Acme');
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
    const shown = input('tenant.list.validateExpireAt').value;
    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();

    expect(shown).toBe('2026-12-31 23:59:59');
    const { expireAt } = api.edit.mock.calls[0]![0] as { expireAt: string };
    expect(expireAt).toBe('2026-12-31T23:59:59+14:00');
  });

  it('does not send the listed expire time back when editing a tenant', async () => {
    api.edit.mockResolvedValue({});
    // 编辑不改到期时间（续费另有入口），列表里的到期时间只用于显示，后端只接受带时区的 RFC 3339。
    await mountTenant({
      contactName: 'Owner',
      contactPhone: '',
      domain: '',
      expireAt: '2027-01-01 08:00:00',
      id: 'acme',
      name: 'Acme',
      packageId: 'pkg_1',
      status: 1,
    });
    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();

    expect(api.edit).toHaveBeenCalledOnce();
    expect(api.edit.mock.calls[0]![0]).toMatchObject({ expireAt: '', id: 'acme', name: 'Acme' });
  });
});
