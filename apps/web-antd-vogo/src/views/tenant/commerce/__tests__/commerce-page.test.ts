import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import CommercePage from '../index.vue';

const api = vi.hoisted(() => ({
  access: vi.fn(),
  batchClose: vi.fn(),
  batchReview: vi.fn(),
  contracts: vi.fn(),
  invoices: vi.fn(),
  orders: vi.fn(),
  pay: vi.fn(),
  paymentChannels: vi.fn(),
  payments: vi.fn(),
  refund: vi.fn(),
  refunds: vi.fn(),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: api.access }) }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: object) =>
    params && key.startsWith('tenant.commerce.batch') ? key + JSON.stringify(params) : key,
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [slots.search?.(), slots.batch?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/platform/commerce', () => ({
  applyCommerceInvoiceApi: vi.fn(),
  batchCloseCommerceOrdersApi: api.batchClose,
  batchReviewCommerceContractsApi: api.batchReview,
  closeCommerceOrderApi: vi.fn(),
  createCommerceOrderApi: vi.fn(),
  createCommerceRefundApi: api.refund,
  getCommerceContractListApi: api.contracts,
  getCommerceInvoiceListApi: api.invoices,
  getCommerceOrderListApi: api.orders,
  getCommercePaymentChannelListApi: api.paymentChannels,
  getCommercePaymentListApi: api.payments,
  getCommerceRefundListApi: api.refunds,
  payCommerceOrderApi: api.pay,
  saveCommerceContractApi: vi.fn(),
  updateCommerceContractStatusApi: vi.fn(),
  updateCommerceInvoiceStatusApi: vi.fn(),
}));
vi.mock('#/api/system/attachment', () => ({ signAttachmentUrlApi: vi.fn() }));
vi.mock('#/api/tenant/package', () => ({
  getTenantPackageListApi: vi.fn(async () => ({ items: [], total: 0 })),
}));
vi.mock('#/api/tenant/tenant', () => ({
  getTenantListApi: vi.fn(async () => ({ items: [], total: 0 })),
}));

const cleanup: (() => void)[] = [];
const appErrors: unknown[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(CommercePage) });
  app.use(Antd);
  app.directive('access', {});
  // 弹窗确定按钮抛出的接口错误由请求层提示，这里收下，避免成为未处理的拒绝。
  app.config.errorHandler = (error) => {
    appErrors.push(error);
  };
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}

function buttons(text: string, root: ParentNode = document) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].filter(
    (button) => button.textContent?.trim() === text,
  );
}

async function clickButton(text: string, root: ParentNode = document) {
  const [button] = buttons(text, root);
  if (!button) throw new Error(`missing button ${text}`);
  button.click();
  await flush();
}

async function openTab(text: string) {
  const tab = [...document.querySelectorAll<HTMLElement>('.ant-tabs-tab-btn')].find(
    (item) => item.textContent?.trim() === text,
  );
  if (!tab) throw new Error(`missing tab ${text}`);
  tab.click();
  await flush();
}

function openModal() {
  const modal = [...document.querySelectorAll<HTMLElement>('.ant-modal-wrap')].find(
    (wrap) => wrap.style.display !== 'none',
  );
  if (!modal) throw new Error('no open modal');
  return modal;
}

async function confirmModal() {
  openModal().querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
}

async function typeInto(input: HTMLInputElement | HTMLTextAreaElement, value: string) {
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

function tableRows() {
  return [...document.querySelectorAll<HTMLElement>('.ant-tabs-tabpane-active tr.ant-table-row')];
}

function order(overrides: Record<string, unknown> = {}) {
  return {
    amountCents: 9900,
    createdAt: '2026-12-01 10:00:00',
    currency: 'CNY',
    tenantId: 'acme',
    id: 'order-1',
    months: 12,
    orderNo: 'NO-1',
    orderType: 'platform',
    packageName: 'Pro',
    payMethod: 'alipay',
    status: 1,
    tenantName: 'Acme',
    ...overrides,
  };
}

function refund(overrides: Record<string, unknown> = {}) {
  return {
    amountCents: 3000,
    createdAt: '2026-12-02 10:00:00',
    id: 'refund-pending',
    lastError: '',
    lastErrorCode: '',
    orderId: 'order-1',
    orderNo: 'NO-1',
    provider: 'alipay',
    providerRefundNo: '',
    providerTypeName: 'Alipay',
    reason: 'duplicate charge',
    refundedAt: '',
    status: 'pending',
    ...overrides,
  };
}

beforeEach(() => {
  appErrors.length = 0;
  api.access.mockReturnValue(true);
  api.batchClose.mockResolvedValue({ items: [{ orderId: 'order-1', status: 3 }] });
  api.batchReview.mockResolvedValue({});
  api.orders.mockResolvedValue({ items: [order()], total: 1 });
  api.paymentChannels.mockResolvedValue({
    items: [
      { code: 'alipay', manualConfirm: false, name: 'Alipay' },
      { code: 'offline', manualConfirm: true, name: 'Bank transfer' },
    ],
  });
  api.payments.mockResolvedValue({ items: [], total: 0 });
  api.refunds.mockResolvedValue({ items: [], total: 0 });
  api.invoices.mockResolvedValue({ items: [], total: 0 });
  api.contracts.mockResolvedValue({ items: [], total: 0 });
  api.pay.mockResolvedValue({ expireAt: '', orderId: 'order-1', status: 2 });
  api.refund.mockResolvedValue({ id: 'refund-1', status: 'processing' });
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('confirming an offline payment', () => {
  it('requires a receipt voucher before confirming a payment', async () => {
    const warning = vi.spyOn(message, 'warning');
    await mountPage();

    await clickButton('tenant.commerce.confirmPayment', tableRows()[0]);
    const modal = openModal();
    const voucher = modal.querySelector<HTMLInputElement>('input[maxlength="128"]')!;
    const remark = modal.querySelector<HTMLTextAreaElement>('textarea')!;
    expect(voucher).not.toBeNull();

    await typeInto(voucher, '   ');
    await confirmModal();
    expect(warning).toHaveBeenCalledWith('tenant.commerce.validateVoucherNo');
    expect(api.pay).not.toHaveBeenCalled();

    await typeInto(voucher, ' TX-20261201 ');
    await typeInto(remark, `received by bank ${'x'.repeat(600)}`);
    await confirmModal();

    expect(api.pay).toHaveBeenCalledWith({
      orderId: 'order-1',
      provider: 'offline',
      remark: `received by bank ${'x'.repeat(500 - 'received by bank '.length)}`,
      voucherNo: 'TX-20261201',
    });
  });

  it('ignores repeated confirmation while the payment request is in flight', async () => {
    let finish: (value: unknown) => void = () => {};
    api.pay.mockImplementation(() => new Promise((resolve) => (finish = resolve)));
    await mountPage();

    await clickButton('tenant.commerce.confirmPayment', tableRows()[0]);
    await typeInto(openModal().querySelector<HTMLInputElement>('input[maxlength="128"]')!, 'TX-1');
    await confirmModal();
    await confirmModal();

    expect(api.pay).toHaveBeenCalledTimes(1);
    finish({ expireAt: '', orderId: 'order-1', status: 2 });
    await flush();
  });

  // 渠道类型名由后端按界面语言翻译后返回，收款记录照原样显示，确认人也列出来。
  it('lists payments with the channel type name translated by the server and who confirmed them', async () => {
    api.payments.mockResolvedValue({
      items: [
        {
          amountCents: 9900,
          confirmedAt: '2026-12-01 11:00:00',
          confirmedByName: 'Alice',
          id: 'payment-1',
          orderId: 'order-1',
          orderNo: 'NO-1',
          paidAt: '2026-12-01 11:00:00',
          provider: 'offline',
          providerTradeNo: 'TX-1',
          providerTypeName: 'Offline payment',
          remark: '',
          status: 2,
        },
      ],
      total: 1,
    });
    await mountPage();

    await openTab('tenant.commerce.payments');

    const cells = [...tableRows()[0]!.querySelectorAll('td')].map((cell) =>
      cell.textContent?.trim(),
    );
    expect(cells).toContain('Offline payment');
    expect(cells).not.toContain('offline');
    expect(cells).toContain('Alice');
  });
});

describe('refund request ids', () => {
  it('retries pending refunds from the refund table with the original request id', async () => {
    api.payments.mockResolvedValue({
      items: [{ amountCents: 3000, id: 'payment-1', orderNo: 'NO-1', status: 2 }],
      total: 1,
    });
    api.refunds.mockResolvedValue({
      items: [refund(), refund({ id: 'refund-done', status: 'success' })],
      total: 2,
    });
    await mountPage();

    await openTab('tenant.commerce.payments');
    expect(buttons('tenant.commerce.retryRefund')).toHaveLength(0);

    await openTab('tenant.commerce.refunds');
    const [pendingRow, doneRow] = tableRows();
    expect(buttons('tenant.commerce.retryRefund', doneRow)).toHaveLength(0);
    await clickButton('tenant.commerce.retryRefund', pendingRow);
    await confirmModal();

    expect(api.refund).toHaveBeenCalledWith({
      amountCents: 3000,
      orderId: 'order-1',
      reason: 'duplicate charge',
      requestId: 'refund-pending',
    });
  });

  // 请求号在打开退款弹窗时生成；提交失败后再点确定沿用同一个，后端据此去重，不会退两次。
  it('keeps one request id for every submit of the same refund', async () => {
    vi.spyOn(globalThis.crypto, 'randomUUID')
      .mockReturnValueOnce('11111111-2222-3333-4444-555555555555')
      .mockReturnValueOnce('99999999-8888-7777-6666-555555555555');
    api.orders.mockResolvedValue({ items: [order({ status: 2 })], total: 1 });
    api.refund
      .mockRejectedValueOnce(new Error('network'))
      .mockResolvedValueOnce({ id: 'refund-1', status: 'processing' });
    await mountPage();

    await clickButton('tenant.commerce.refunds', tableRows()[0]);
    await confirmModal();
    await confirmModal();

    expect(api.refund).toHaveBeenCalledTimes(2);
    const requestIds = api.refund.mock.calls.map(([params]) => params.requestId);
    expect(requestIds).toEqual([
      '11111111222233334444555555555555',
      '11111111222233334444555555555555',
    ]);
    expect(appErrors).toHaveLength(1);
  });
});

async function toggleRow(index = 0) {
  const box = tableRows()[index]?.querySelector<HTMLInputElement>('input[type="checkbox"]');
  if (!box) throw new Error('missing row selection');
  box.click();
  await flush();
}

async function confirmBatch() {
  const ok = document.querySelector<HTMLButtonElement>('.ant-popover .ant-btn-primary');
  if (!ok) throw new Error('missing batch confirmation');
  ok.click();
  await flush();
}

describe('subscription batch actions', () => {
  it('confirms the total and tenant count across pages, reports each outcome and clears selection', async () => {
    const second = order({ id: 'order-2', orderNo: 'NO-2', amountCents: 120, tenantId: 'acme' });
    const third = order({ id: 'order-3', orderNo: 'NO-3', amountCents: 500, tenantId: 'other' });
    api.orders.mockImplementation(async ({ page }) => ({
      items: page === 1 ? [order(), second] : [third],
      total: 11,
    }));
    api.batchClose.mockResolvedValue({
      items: [
        { orderId: 'order-1', status: 3 },
        { orderId: 'order-2', status: 2 },
        { orderId: 'order-3', status: 0, reason: 'Channel unavailable' },
      ],
    });
    const host = await mountPage();
    expect(buttons('tenant.commerce.batchClose')[0]?.disabled).toBe(true);
    await toggleRow();
    await toggleRow(1);
    host.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    await flush();
    await toggleRow();
    await clickButton('tenant.commerce.batchClose');
    const confirmation = document.querySelector('.ant-popover')?.textContent;
    expect(confirmation).toContain('"tenants":2');
    expect(confirmation).toContain('"count":3');
    expect(confirmation).toContain('CNY 105.20');
    expect(confirmation).toContain('tenant.commerce.batchCloseRisk');
    expect(api.batchClose).not.toHaveBeenCalled();
    await confirmBatch();
    expect(api.batchClose).toHaveBeenCalledExactlyOnceWith(['order-1', 'order-2', 'order-3']);
    const detail = openModal().textContent;
    for (const text of [
      'NO-1',
      'NO-2',
      'NO-3',
      'Channel unavailable',
      '"closed":1',
      '"paid":1',
      '"failed":1',
    ])
      expect(detail).toContain(text);
    expect(buttons('tenant.commerce.batchClose')[0]?.disabled).toBe(true);
    expect(appErrors).toEqual([]);
  });

  it('separates currencies, blocks hidden amounts and clears selection on query changes', async () => {
    api.orders.mockResolvedValue({
      items: [
        order(),
        order({ id: 'usd', currency: 'USD', amountCents: 1234 }),
        order({ id: 'redacted', amountCents: undefined }),
      ],
      total: 3,
    });
    const host = await mountPage();
    await toggleRow();
    await toggleRow(1);
    await toggleRow(2);
    expect(buttons('tenant.commerce.batchClose')[0]?.disabled).toBe(true);
    await toggleRow(2);
    await clickButton('tenant.commerce.batchClose');
    const confirmation = document.querySelector('.ant-popover')?.textContent;
    expect(confirmation).toContain('CNY 99.00 + USD 12.34');
    document.querySelector<HTMLButtonElement>('.ant-popover .ant-btn-default')!.click();
    await flush();
    expect(api.batchClose).not.toHaveBeenCalled();
    await clickButton('common.refresh');
    expect(host.querySelectorAll('.ant-table-row-selected')).toHaveLength(0);
    await toggleRow();
    await clickButton('common.reset');
    expect(host.querySelectorAll('.ant-table-row-selected')).toHaveLength(0);
    await toggleRow();
    await clickButton('common.search');
    expect(host.querySelectorAll('.ant-table-row-selected')).toHaveLength(0);
  });

  it('keeps paid orders selectable for export but never closes a mixed selection', async () => {
    api.orders.mockResolvedValue({ items: [order(), order({ id: 'paid', status: 2 })], total: 2 });
    await mountPage();
    await toggleRow();
    await toggleRow(1);
    expect(buttons('tenant.commerce.batchClose')[0]?.disabled).toBe(true);
    await toggleRow(1);
    expect(buttons('tenant.commerce.batchClose')[0]?.disabled).toBe(false);
    await clickButton('operations.common.clearSelection');
    expect(buttons('tenant.commerce.batchClose')[0]?.disabled).toBe(true);
  });

  it('keeps export selection on every tab without batch permissions and clears it on tab changes', async () => {
    api.access.mockImplementation(
      (codes: string[]) =>
        !codes.some((code) =>
          [
            'tenant:commerce:batch-close',
            'tenant:commerce:contract',
            'tenant:commerce:pay',
          ].includes(code),
        ),
    );
    for (const request of [api.orders, api.payments, api.refunds, api.invoices, api.contracts]) {
      request.mockResolvedValue({ items: [{ ...order(), status: 'draft' }], total: 11 });
    }
    const host = await mountPage();
    expect(api.paymentChannels).not.toHaveBeenCalled();
    for (const tab of ['orders', 'payments', 'refunds', 'fileInvoice', 'contracts']) {
      if (tab !== 'orders') await openTab(`tenant.commerce.${tab}`);
      expect(buttons('tenant.commerce.batchClose')).toHaveLength(0);
      expect(buttons('tenant.commerce.batchReview')).toHaveLength(0);
      expect(
        host.querySelector<HTMLInputElement>('.ant-tabs-tabpane-active tbody input')?.checked,
      ).toBe(false);
      await toggleRow();
      expect(buttons('operations.common.clearSelection')[0]?.disabled).toBe(false);
      expect(host.querySelector('.ant-tabs-tabpane-active .ant-pagination-item-2')).not.toBeNull();
    }
  });

  it('submits only drafts or rejected contracts with attachments and preserves failed selections', async () => {
    api.contracts.mockResolvedValue({
      items: [
        { id: 'c1', status: 'draft', attachmentUrl: 'https://example.com/a.pdf' },
        { id: 'c2', status: 'rejected', attachmentId: '10' },
        { id: 'c3', status: 'draft', attachmentId: '0' },
        { id: 'c4', status: 'approved', attachmentId: '12' },
      ],
      total: 4,
    });
    await mountPage();
    await openTab('tenant.commerce.contracts');
    await toggleRow();
    await toggleRow(1);
    for (const i of [2, 3]) {
      await toggleRow(i);
      expect(buttons('tenant.commerce.batchReview')[0]?.disabled).toBe(true);
      await toggleRow(i);
    }
    api.batchReview.mockRejectedValueOnce(new Error('status changed'));
    await clickButton('tenant.commerce.batchReview');
    await confirmBatch();
    expect(api.batchReview).toHaveBeenCalledExactlyOnceWith(['c1', 'c2']);
    expect(buttons('tenant.commerce.batchReview')[0]?.disabled).toBe(false);
    expect(appErrors).toEqual([]);
  });
});
