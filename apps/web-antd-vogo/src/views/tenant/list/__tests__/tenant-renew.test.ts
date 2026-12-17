import type { TenantApi } from '#/api/tenant/tenant';

import { createApp, h, nextTick, ref } from 'vue';

import { setCurrentTimezone } from '@vben/utils';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { setupDatePickerTimezone } from '#/adapter/date-picker-timezone';
import { parseInterfaceTime } from '#/utils/interface-time';

import TenantRenew from '../renew-tenant.vue';
import { isRenewDayDisabled, recordSpan, renewSpan } from '../renewal';

const api = vi.hoisted(() => ({ records: vi.fn(), renew: vi.fn() }));
// 应用里 ant-design-vue 用的是 es 版；vitest 加载的是 CommonJS 版（lib），选择器读的是 lib 里那份 dayjs 配置。
vi.mock(
  'ant-design-vue/es/vc-picker/generate/dayjs',
  () => import('ant-design-vue/lib/vc-picker/generate/dayjs'),
);
vi.mock('#/locales', () => ({
  $t: (key: string, named?: Record<string, unknown>) =>
    named ? `${key}(${Object.values(named).join(',')})` : key,
}));
vi.mock('#/api/tenant/tenant', () => ({
  getTenantRenewRecordsApi: api.records,
  renewTenantApi: api.renew,
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function tenant(expireAt: string): TenantApi.Item {
  return { expireAt, id: 't_acme', name: 'Acme' } as TenantApi.Item;
}

async function mountRenew(record: TenantApi.Item) {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const success = vi.fn();
  const app = createApp({
    render: () =>
      h(TenantRenew, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        onSuccess: success,
        open: open.value,
        tenant: record,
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
  return { open, success };
}

function shortcut(label: string) {
  return [...document.querySelectorAll<HTMLElement>('.ant-radio-button-wrapper')].find(
    (item) => item.textContent?.trim() === label,
  )!;
}

function clickOk() {
  document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date('2026-12-16T02:00:00Z'));
  // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
  setCurrentTimezone('Pacific/Kiritimati');
  setupDatePickerTimezone();
  api.records.mockResolvedValue({ items: [], total: 0 });
  api.renew.mockResolvedValue({ expireAt: '' });
});

afterEach(() => {
  setCurrentTimezone();
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  vi.useRealTimers();
});

describe('tenant renewal dialog', () => {
  it('renews to the end of the shortcut day counted from the current expiry', async () => {
    // 2027-09-16T08:16:07Z 在 +14 时区是 9 月 16 日 22:16:07，续一年到 2028 年 9 月 16 日当天结束。
    const { open, success } = await mountRenew(tenant('2027-09-16T08:16:07Z'));

    // 日期面板打开到起算那天所在的月份：到期日当天还能选（当天最后一秒晚于原到期时间），前一天不能选。
    document
      .querySelector<HTMLInputElement>('input[placeholder="tenant.list.validateRenewTo"]')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const cell = (day: string) => document.querySelector(`.ant-picker-cell[title="${day}"]`);
    expect(cell('2027-09-16')?.classList.contains('ant-picker-cell-disabled')).toBe(false);
    expect(cell('2027-09-15')?.classList.contains('ant-picker-cell-disabled')).toBe(true);

    shortcut('tenant.list.spanYear').click();
    await flush();
    const preview = document.querySelector('.ant-modal-body .text-xs')?.textContent;
    clickOk();
    await flush();

    expect(api.renew).toHaveBeenCalledWith('t_acme', '2028-09-16T23:59:59+14:00', '');
    expect(preview).toContain('2028-09-16 23:59:59');
    expect(preview).toContain('tenant.list.spanYear');
    expect(success).toHaveBeenCalledOnce();
    expect(open.value).toBe(false);
  });

  it('counts an expired tenant from now and asks for a date before renewing', async () => {
    await mountRenew(tenant('2026-10-01T00:00:00Z'));

    clickOk();
    await flush();
    expect(api.renew).not.toHaveBeenCalled();
    expect(document.querySelector('.ant-form-item-explain-error')?.textContent).toBe(
      'tenant.list.validateRenewTo',
    );

    shortcut('tenant.list.spanMonths(3)').click();
    await flush();
    clickOk();
    await flush();
    // 现在是 +14 时区的 12 月 16 日 16:00，加三个月是 2027 年 3 月 16 日。
    expect(api.renew).toHaveBeenCalledWith('t_acme', '2027-03-16T23:59:59+14:00', '');
  });

  it('shows the latest renewals as a timeline and the rest in a paged drawer', async () => {
    const record = (overrides: Partial<TenantApi.RenewRecord>): TenantApi.RenewRecord => ({
      createdAt: '2026-11-01T02:00:00Z',
      id: 'r1',
      newExpireAt: '2027-12-16T08:16:07Z',
      oldExpireAt: '2027-09-16T08:16:07Z',
      operatorId: '0',
      operatorName: '',
      orderNo: '',
      remark: '',
      source: 'platform',
      tenantId: 't_acme',
      ...overrides,
    });
    api.records.mockResolvedValue({
      items: [
        record({ id: 'r1', orderNo: 'ORD1', source: 'order' }),
        record({
          id: 'r2',
          newExpireAt: '2027-11-01T02:00:00Z',
          oldExpireAt: '',
          operatorId: '1',
          operatorName: 'Admin (admin)',
          remark: 'manual',
        }),
      ],
      total: 25,
    });
    await mountRenew(tenant('2027-12-16T08:16:07Z'));

    expect(api.records).toHaveBeenCalledWith('t_acme', 1, 3);
    const rows = [...document.querySelectorAll('.ant-modal-body .ant-timeline-item')].map((row) =>
      row.textContent?.replaceAll(/\s+/g, ' '),
    );
    expect(rows[0]).toContain('tenant.list.renewSpan(tenant.list.spanMonths(3))');
    expect(rows[0]).toContain('tenant.list.renewSourceOrder');
    // 每项都带字段名：续费时间、到期时间、订单号、操作人、备注。
    expect(rows[0]).toContain('core.text.label(tenant.list.renewAt)2026-11-01 16:00');
    expect(rows[0]).toContain('core.text.label(tenant.list.expireAt)2027-09-16 → 2027-12-16');
    expect(rows[0]).toContain('core.text.label(tenant.commerce.orderNo)ORD1');
    expect(rows[0]).not.toContain('tenant.detail.operator');
    expect(rows[1]).toContain('tenant.list.renewSpan(tenant.list.spanYear)');
    expect(rows[1]).toContain('tenant.list.renewSourcePlatform');
    expect(rows[1]).toContain(
      'core.text.label(tenant.list.expireAt)tenant.detail.noExpiry → 2027-11-01',
    );
    expect(rows[1]).toContain('core.text.label(tenant.detail.operator)Admin (admin)');
    expect(rows[1]).toContain('core.text.label(tenant.common.remark)manual');
    expect(rows[1]).not.toContain('tenant.commerce.orderNo');

    [...document.querySelectorAll<HTMLButtonElement>('.ant-modal-body button')]
      .find((button) => button.textContent?.includes('tenant.list.renewRecordsAll(25)'))!
      .click();
    await flush();

    expect(api.records).toHaveBeenLastCalledWith('t_acme', 1, 10);
    expect(document.querySelectorAll('.ant-drawer .ant-timeline-item')).toHaveLength(2);
    expect(document.querySelector('.ant-drawer .ant-pagination-total-text')?.textContent).toBe(
      'page.list.total(25)',
    );
    document.querySelector<HTMLElement>('.ant-drawer .ant-pagination-item-2')!.click();
    await flush();
    expect(api.records).toHaveBeenLastCalledWith('t_acme', 2, 10);
  });
});

describe('renewal date rules', () => {
  it('keeps the current expiry day only when its last second still extends the tenant', () => {
    setCurrentTimezone('Asia/Shanghai');
    const midday = parseInterfaceTime('2027-09-16T12:00:00+08:00');
    const lastSecond = parseInterfaceTime('2027-09-16T23:59:59+08:00');
    const day = (text: string) => dayjs.tz(text, 'Asia/Shanghai');

    expect(isRenewDayDisabled(day('2027-09-15'), midday)).toBe(true);
    expect(isRenewDayDisabled(day('2027-09-16'), midday)).toBe(false);
    expect(isRenewDayDisabled(day('2027-09-16'), lastSecond)).toBe(true);
    expect(isRenewDayDisabled(day('2037-09-16'), midday)).toBe(false);
    expect(isRenewDayDisabled(day('2037-09-17'), midday)).toBe(true);
  });

  it('splits an extension into years, months and whole days', () => {
    const from = parseInterfaceTime('2027-01-31T10:00:00Z');

    expect(renewSpan(from, parseInterfaceTime('2028-03-05T23:59:59Z'))).toEqual({
      days: 5,
      months: 1,
      years: 1,
    });
    expect(renewSpan(from, parseInterfaceTime('2027-01-31T18:00:00Z'))).toEqual({
      days: 1,
      months: 0,
      years: 0,
    });
    expect(
      recordSpan({
        createdAt: '2027-03-01T00:00:00Z',
        id: 'r',
        newExpireAt: '2027-04-01T00:00:00Z',
        oldExpireAt: '2027-01-01T00:00:00Z',
        operatorId: '1',
        operatorName: '',
        orderNo: '',
        remark: '',
        source: 'platform',
        tenantId: 't',
      }),
    ).toEqual({ days: 0, months: 1, years: 0 });
  });
});
