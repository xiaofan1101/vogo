import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import TenantEdit from '../edit.vue';

const api = vi.hoisted(() => ({ edit: vi.fn(), editQuota: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/api/tenant/package', () => ({
  getTenantPackageDetailApi: vi.fn().mockResolvedValue({ maxStorage: 0, maxUsers: 0 }),
  getTenantPackageListApi: vi.fn().mockResolvedValue({
    items: [{ id: 'pkg_1', name: 'Basic', status: 1 }],
  }),
}));
vi.mock('#/api/tenant/tenant', () => ({
  editTenantApi: api.edit,
  editTenantQuotaApi: api.editQuota,
  getTenantDetailApi: vi.fn(),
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

function input(placeholder: string) {
  return document.querySelector<HTMLInputElement>(
    `.ant-modal input[placeholder="${placeholder}"]`,
  )!;
}

async function type(placeholder: string, value: string) {
  const target = input(placeholder);
  target.value = value;
  target.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

afterEach(() => {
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
    await mountNewTenant();
    await type('tenant.list.validateName', 'Acme');
    await type('tenant.list.validateContact', 'Alice');
    document
      .querySelector<HTMLElement>('.ant-modal .ant-select-selector')!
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
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();

    // 到期时间是一个时刻：只发日期时后端按 UTC 零点保存，其他时区显示成前一天或当天上午。
    expect(shown).toBe('2026-12-31 23:59:59');
    expect(api.edit).toHaveBeenCalledOnce();
    const { expireAt } = api.edit.mock.calls[0]![0] as { expireAt: string };
    expect(expireAt).toMatch(RFC3339_WITH_OFFSET);
    expect(dayjs(expireAt).format('YYYY-MM-DD HH:mm:ss')).toBe(shown);
  });
});
