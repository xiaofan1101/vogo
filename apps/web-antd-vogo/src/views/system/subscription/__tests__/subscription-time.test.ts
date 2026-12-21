import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import { formatDateTime } from '@vben/utils';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import SubscriptionPage from '../index.vue';

const api = vi.hoisted(() => ({ orders: vi.fn(), overview: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.summary?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/system/subscription', () => ({
  cancelSubscriptionOrderApi: vi.fn(),
  getSubscriptionOrderListApi: api.orders,
  getSubscriptionOverviewApi: api.overview,
  renewSubscriptionApi: vi.fn(),
}));

// 后端按 UTC 的 RFC 3339 返回时间。
const EXPIRE_AT = '2026-12-31T15:59:59Z';
const GRACE_ENDS_AT = '2027-01-07T15:59:59Z';
const ORDER_CREATED_AT = '2026-12-01T02:03:04Z';
const ORDER_PAID_AT = '2026-12-01T02:10:00Z';

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('subscription time display', () => {
  it('shows expiry, grace end and order times like the other pages', async () => {
    api.overview.mockResolvedValue({
      currency: 'CNY',
      expireAt: EXPIRE_AT,
      graceDays: 7,
      graceEndsAt: GRACE_ENDS_AT,
      lifecycle: 'expired',
      modules: [],
      monthlyPriceCents: 1000,
      offlinePaymentInstruction: '',
      packageId: 'pkg_1',
      packageName: 'Basic',
      pendingRenewal: null,
      quotas: [],
      readOnly: true,
      remainingDays: 0,
      renewalOptions: [],
      status: 3,
      tenantId: 'acme',
      tenantName: 'Acme',
    });
    api.orders.mockResolvedValue({
      items: [
        {
          amountCents: 12_000,
          createdAt: ORDER_CREATED_AT,
          currency: 'CNY',
          id: '1',
          months: 12,
          orderNo: 'R001',
          orderType: 'renewal',
          packageName: 'Basic',
          paidAt: ORDER_PAID_AT,
          payMethod: 'offline',
          payMethodTypeName: 'offline',
          status: 2,
          subject: 'renewal',
        },
      ],
      total: 1,
    });
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({ render: () => h(SubscriptionPage) });
    app.use(Antd);
    app.directive('access', {});
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    await flush();

    const text = document.body.textContent ?? '';
    for (const value of [EXPIRE_AT, GRACE_ENDS_AT, ORDER_CREATED_AT, ORDER_PAID_AT]) {
      expect(text).toContain(formatDateTime(value));
    }
  });
});
