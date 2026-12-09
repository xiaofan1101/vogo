import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import CommercePage from '../index.vue';

const api = vi.hoisted(() => ({
  contracts: vi.fn(),
  invoices: vi.fn(),
  orders: vi.fn(),
  pay: vi.fn(),
  paymentChannels: vi.fn(),
  payments: vi.fn(),
  refund: vi.fn(),
  refunds: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/platform/commerce', () => ({
  applyCommerceInvoiceApi: vi.fn(),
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
