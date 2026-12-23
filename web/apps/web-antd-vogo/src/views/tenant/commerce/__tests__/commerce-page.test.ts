import type { Slots } from 'vue';

import { createApp, h, nextTick, reactive } from 'vue';

import { formatDateTime } from '@vben/utils';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import CommercePage from '../index.vue';

const api = vi.hoisted(() => ({
  access: vi.fn(),
  user: vi.fn(),
  applyInvoice: vi.fn(),
  batchClose: vi.fn(),
  batchReview: vi.fn(),
  contracts: vi.fn(),
  createOrder: vi.fn(),
  invoices: vi.fn(),
  orders: vi.fn(),
  pay: vi.fn(),
  paymentChannels: vi.fn(),
  payments: vi.fn(),
  refund: vi.fn(),
  refunds: vi.fn(),
  saveContract: vi.fn(),
  updateInvoice: vi.fn(),
}));
vi.mock('@vben/stores', () => ({ useUserStore: api.user }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: api.access }) }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: object) =>
    params && key.startsWith('tenant.commerce.batch') ? key + JSON.stringify(params) : key,
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['openDeleted', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          slots.search?.(),
          slots.batch?.(),
          slots.actions?.(),
          slots.extra?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('#/api/platform/commerce', () => ({
  applyCommerceInvoiceApi: api.applyInvoice,
  batchCloseCommerceOrdersApi: api.batchClose,
  batchReviewCommerceContractsApi: api.batchReview,
  closeCommerceOrderApi: vi.fn(),
  createCommerceOrderApi: api.createOrder,
  createCommerceRefundApi: api.refund,
  getCommerceContractListApi: api.contracts,
  getCommerceInvoiceListApi: api.invoices,
  getCommerceOrderListApi: api.orders,
  getCommercePaymentChannelListApi: api.paymentChannels,
  getCommercePaymentListApi: api.payments,
  getCommerceRefundListApi: api.refunds,
  payCommerceOrderApi: api.pay,
  createCommerceContractApi: api.saveContract,
  updateCommerceContractApi: api.saveContract,
  updateCommerceContractStatusApi: vi.fn(),
  updateCommerceInvoiceStatusApi: api.updateInvoice,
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

async function submitSlowRequest(modal: HTMLElement) {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  modal.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await vi.advanceTimersByTimeAsync(3000);
  vi.useRealTimers();
}

async function collapseModal() {
  const modal = openModal();
  await clickButton('common.collapse', modal);
  await vi.waitFor(() => expect(modal.style.display).toBe('none'));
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
    canInvoice: overrides.status === 2,
    canRefund: overrides.status === 2,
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
    tenantId: 'acme',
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
  sessionStorage.clear();
  appErrors.length = 0;
  api.user.mockReturnValue({ userInfo: { tenantId: 'platform', userId: 'A' } });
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
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('submitting commerce forms', () => {
  it.each([
    ['tenant.commerce.createOrder', api.createOrder],
    ['tenant.commerce.contract', api.saveContract],
    ['tenant.commerce.confirmPayment', api.pay],
    ['tenant.commerce.applyInvoice', api.applyInvoice],
    ['tenant.commerce.refunds', api.refund],
    ['tenant.commerce.reject', api.updateInvoice],
  ] as const)(
    'prevents repeated submission of %s and allows retry after failure',
    async (label, save) => {
      const first = Promise.withResolvers<unknown>();
      save.mockReturnValueOnce(first.promise).mockResolvedValueOnce({ status: 'success' });
      if (save === api.refund || save === api.applyInvoice) {
        api.orders.mockResolvedValue({ items: [order({ status: 2 })], total: 1 });
      }
      if (save === api.updateInvoice) {
        api.invoices.mockResolvedValue({
          items: [{ id: 'invoice-1', status: 'applied' }],
          total: 1,
        });
      }
      await mountPage();
      if (save === api.updateInvoice) await openTab('tenant.commerce.fileInvoice');
      await clickButton(label);
      const modal = openModal();
      if (save === api.pay) {
        await typeInto(modal.querySelector<HTMLInputElement>('input[maxlength="128"]')!, 'TX-1');
      }
      const ok = modal.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!;
      const cancel = modal.querySelector<HTMLButtonElement>('.ant-modal-footer button')!;
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      ok.click();
      ok.click();
      await vi.advanceTimersByTimeAsync(2999);
      expect(save).toHaveBeenCalledTimes(1);
      expect(ok.classList.contains('ant-btn-loading')).toBe(true);
      expect(modal.querySelector('.ant-modal-close')).toBeNull();
      expect(cancel.disabled).toBe(true);
      cancel.click();
      await vi.advanceTimersByTimeAsync(1);
      vi.useRealTimers();
      expect(openModal()).toBe(modal);
      expect(cancel.disabled).toBe(false);
      expect(cancel.textContent).toBe('common.collapse');
      await confirmModal();
      expect(save).toHaveBeenCalledTimes(1);
      const failure = new Error('try again');
      first.reject(failure);
      await flush();
      expect(appErrors).toContain(failure);
      expect(cancel.textContent).not.toBe('common.collapse');
      await confirmModal();
      expect(save).toHaveBeenCalledTimes(2);
      expect(save === api.updateInvoice ? api.invoices : api.orders).toHaveBeenCalledTimes(2);
    },
  );
});

describe('order row actions', () => {
  it.each([
    ['a paid order', { canInvoice: true, canRefund: true }, 1, 1],
    ['a fully invoiced order', { canInvoice: false, canRefund: true }, 0, 1],
    ['a fully refunded order', { canInvoice: false, canRefund: false }, 0, 0],
  ])('offers only the actions %s still allows', async (_, flags, invoiceButtons, refundButtons) => {
    api.orders.mockResolvedValue({ items: [order({ status: 2, ...flags })], total: 1 });

    await mountPage();

    const row = tableRows()[0];
    expect(buttons('tenant.commerce.applyInvoice', row)).toHaveLength(invoiceButtons);
    expect(buttons('tenant.commerce.refunds', row)).toHaveLength(refundButtons);
  });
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
        {
          confirmedAt: '',
          confirmedByName: '',
          id: 'payment-2',
          orderNo: 'NO-2',
          provider: 'alipay',
          providerTypeName: 'Alipay',
          status: 2,
        },
      ],
      total: 2,
    });
    await mountPage();

    await openTab('tenant.commerce.payments');

    const cells = [...tableRows()[0]!.querySelectorAll('td')].map((cell) =>
      cell.textContent?.trim(),
    );
    expect(cells).toContain('Offline payment');
    expect(cells).not.toContain('offline');
    expect(cells).toContain('Alice');
    const headers = [...document.querySelectorAll('.ant-tabs-tabpane-active thead th')];
    const confirmedAt = headers.findIndex(
      (header) => header.textContent?.trim() === 'tenant.commerce.confirmedAt',
    );
    expect(cells[confirmedAt]).toBe(formatDateTime('2026-12-01 11:00:00'));
    // 渠道回调没有人工确认时间，和确认人一样显示占位符。
    expect(tableRows()[1]?.querySelectorAll('td')[confirmedAt]?.textContent?.trim()).toBe('-');
  });
});

describe('refund request ids', () => {
  async function dismissRefund() {
    const modal = openModal();
    modal.querySelector<HTMLButtonElement>('.ant-modal-footer button')!.click();
    await vi.waitFor(() => expect(modal.style.display).toBe('none'));
  }

  it('recovers a timed out partial refund after the page is remounted and clears it after acceptance', async () => {
    api.orders.mockResolvedValue({ items: [order({ status: 2 })], total: 1 });
    api.refund.mockRejectedValueOnce(new Error('timeout'));
    async function reopen() {
      cleanup.pop()?.();
      await flush();
      await mountPage();
      await clickButton('tenant.commerce.refunds', tableRows()[0]);
    }
    await reopen();
    await typeInto(openModal().querySelector<HTMLInputElement>('.ant-input-number-input')!, '1200');
    await typeInto(openModal().querySelector<HTMLTextAreaElement>('textarea')!, 'Partial refund');
    await confirmModal();
    await dismissRefund();
    await reopen();
    expect(openModal().textContent).toContain('tenant.commerce.refundOutcomeUnknown');
    await confirmModal();
    expect(api.refund.mock.calls[1]).toEqual(api.refund.mock.calls[0]);
    await reopen();
    expect(openModal().textContent).not.toContain('tenant.commerce.refundOutcomeUnknown');
  });

  it('restores an uncertain refund across normal cancels, isolated by order and operator', async () => {
    const actor = reactive({ tenantId: 'platform', userId: 'A' });
    api.user.mockReturnValue({ userInfo: actor });
    api.orders.mockResolvedValue({
      items: [order({ status: 2 }), order({ status: 2, id: 'order-2' })],
      total: 2,
    });
    api.refund.mockRejectedValueOnce(new Error('timeout'));
    await mountPage();
    const show = (index = 0) => clickButton('tenant.commerce.refunds', tableRows()[index]);
    const reason = () => openModal().querySelector<HTMLTextAreaElement>('textarea')!;
    const amount = () => openModal().querySelector<HTMLInputElement>('.ant-input-number-input')!;
    await show();
    await typeInto(amount(), '1200');
    await typeInto(reason(), 'Duplicate charge');
    await confirmModal();
    await dismissRefund();
    await show(1);
    expect(reason().value).toBe('');
    await dismissRefund();
    actor.userId = 'B';
    await show();
    expect(reason().value).toBe('');
    await dismissRefund();
    actor.tenantId = 'other';
    actor.userId = 'A';
    await show();
    expect(reason().value).toBe('');
    await dismissRefund();
    actor.tenantId = 'platform';
    await show();
    expect(openModal().textContent).toContain('tenant.commerce.refundOutcomeUnknown');
    expect(amount().value).toBe('1200');
    expect(reason().value).toBe('Duplicate charge');
    expect(amount().disabled).toBe(true);
    expect(reason().disabled).toBe(true);
    await dismissRefund();
    await show();
    await confirmModal();
    expect(api.refund).toHaveBeenCalledTimes(2);
    expect(api.refund.mock.calls[1]).toEqual(api.refund.mock.calls[0]);
    await show();
    expect(reason().value).toBe('');
    expect(amount().disabled).toBe(false);
  });

  it('uses the same request from the pending record and clears the matching order on acceptance', async () => {
    api.orders.mockResolvedValue({ items: [order({ status: 2 })], total: 1 });
    api.refund.mockRejectedValueOnce(new Error('timeout'));
    await mountPage();
    await clickButton('tenant.commerce.refunds', tableRows()[0]);
    await typeInto(openModal().querySelector<HTMLTextAreaElement>('textarea')!, 'Duplicate');
    await confirmModal();
    await dismissRefund();
    const first = api.refund.mock.calls[0]![0];
    api.refunds.mockResolvedValue({
      items: [
        refund({ id: first.requestId, amountCents: first.amountCents, reason: first.reason }),
      ],
      total: 1,
    });
    await openTab('tenant.commerce.refunds');
    await clickButton('tenant.commerce.retryRefund', tableRows()[0]);
    expect(openModal().textContent).toContain('tenant.commerce.refundOutcomeUnknown');
    expect(buttons('tenant.commerce.discardRefundRetry', openModal())).toHaveLength(0);
    await confirmModal();
    expect(api.refund).toHaveBeenNthCalledWith(2, first);
    await openTab('tenant.commerce.orders');
    await clickButton('tenant.commerce.refunds', tableRows()[0]);
    expect(openModal().querySelector<HTMLTextAreaElement>('textarea')!.value).toBe('');
    expect(openModal().textContent).not.toContain('tenant.commerce.refundOutcomeUnknown');
  });

  it('closes an open retry when the account changes instead of offering a new refund', async () => {
    const actor = reactive({ tenantId: 'platform', userId: 'A' });
    api.user.mockReturnValue({ userInfo: actor });
    api.orders.mockResolvedValue({ items: [order({ status: 2 })], total: 1 });
    api.refund.mockRejectedValueOnce(new Error('timeout'));
    await mountPage();
    await clickButton('tenant.commerce.refunds', tableRows()[0]);
    await confirmModal();
    const modal = openModal();
    actor.userId = 'B';
    await vi.waitFor(() => expect(modal.style.display).toBe('none'));
    expect(api.refund).toHaveBeenCalledTimes(1);
  });

  it('requires explicit confirmation to discard a failed request and start over', async () => {
    api.orders.mockResolvedValue({ items: [order({ status: 2 })], total: 1 });
    api.refund.mockRejectedValueOnce(new Error('network'));
    await mountPage();
    await clickButton('tenant.commerce.refunds', tableRows()[0]);
    await confirmModal();
    await clickButton('tenant.commerce.discardRefundRetry', openModal());
    expect(api.refund).toHaveBeenCalledTimes(1);
    document.querySelector<HTMLButtonElement>('.ant-popover .ant-btn-primary')!.click();
    await flush();
    const amount = openModal().querySelector<HTMLInputElement>('.ant-input-number-input')!;
    expect(amount.disabled).toBe(false);
    expect(amount.value).toBe('');
    await typeInto(amount, '900');
    await confirmModal();
    expect(api.refund.mock.calls[1]![0].requestId).not.toBe(api.refund.mock.calls[0]![0].requestId);
  });

  it('starts a fresh partial refund when the previous one finishes after reopening', async () => {
    const pending = Promise.withResolvers<{ status: string }>();
    api.orders.mockResolvedValue({ items: [order({ status: 2 })], total: 1 });
    api.refund.mockReturnValueOnce(pending.promise);
    await mountPage();
    const openRefund = () => clickButton('tenant.commerce.refunds', tableRows()[0]);
    const amount = () => openModal().querySelector<HTMLInputElement>('.ant-input-number-input')!;
    const reason = () => openModal().querySelector<HTMLTextAreaElement>('textarea')!;
    await openRefund();
    await typeInto(amount(), '1200');
    await typeInto(reason(), 'First refund');
    await submitSlowRequest(openModal());
    await collapseModal();
    await openRefund();
    expect(amount().disabled).toBe(true);
    pending.resolve({ status: 'success' });
    await flush();
    expect(api.orders).toHaveBeenCalledTimes(2);
    expect(amount().disabled).toBe(false);
    expect(reason().value).toBe('');
    await confirmModal();
    expect(api.refund).toHaveBeenCalledTimes(1);
    await typeInto(amount(), '2400');
    await confirmModal();
    expect(api.refund).toHaveBeenCalledTimes(2);
    const [first, next] = api.refund.mock.calls.map(([data]) => data);
    expect(first).toMatchObject({ amountCents: 1200, reason: 'First refund' });
    expect(next).toMatchObject({ amountCents: 2400, orderId: 'order-1', reason: '' });
    expect(next.requestId).toMatch(/^[a-f0-9]{32}$/);
    expect(next.requestId).not.toBe(first.requestId);
  });

  it('keeps a hidden refund pending without closing or unlocking another order', async () => {
    const first = Promise.withResolvers<{ status: string }>();
    const second = Promise.withResolvers<{ status: string }>();
    const success = vi.spyOn(message, 'success');
    api.orders.mockResolvedValue({
      items: [
        order({ status: 2 }),
        order({ id: 'order-2', orderNo: 'NO-2', status: 2, payMethod: 'offline' }),
      ],
      total: 2,
    });
    api.refund.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
    await mountPage();
    const openRefund = (index: number) =>
      clickButton('tenant.commerce.refunds', tableRows()[index]);
    await openRefund(0);
    await submitSlowRequest(openModal());
    await collapseModal();
    expect(success).not.toHaveBeenCalled();
    await openRefund(0);
    await confirmModal();
    expect(api.refund).toHaveBeenCalledTimes(1);
    await collapseModal();
    await openRefund(1);
    await confirmModal();
    expect(api.refund).toHaveBeenCalledTimes(2);
    expect(api.refund.mock.calls.map(([data]) => data.orderId)).toEqual(['order-1', 'order-2']);
    first.resolve({ status: 'success' });
    await flush();
    expect(success).toHaveBeenCalledExactlyOnceWith('tenant.commerce.refundSucceeded');
    expect(api.orders).toHaveBeenCalledTimes(2);
    expect(openModal().textContent).toContain('tenant.commerce.offlineRefundHint');
    expect(openModal().querySelector<HTMLButtonElement>('.ant-modal-footer button')!.disabled).toBe(
      true,
    );
    await confirmModal();
    expect(api.refund).toHaveBeenCalledTimes(2);
    second.resolve({ status: 'success' });
    await flush();
    expect(success).toHaveBeenLastCalledWith('tenant.commerce.offlineRefundRecorded');
    expect(api.orders).toHaveBeenCalledTimes(3);
  });

  it('does not turn a reopened retry into a new refund once it is accepted', async () => {
    const pending = Promise.withResolvers<{ status: string }>();
    api.refund.mockReturnValueOnce(pending.promise);
    api.refunds.mockResolvedValue({ items: [refund()], total: 1 });
    await mountPage();
    await openTab('tenant.commerce.refunds');
    await clickButton('tenant.commerce.retryRefund', tableRows()[0]);
    await submitSlowRequest(openModal());
    await collapseModal();
    await clickButton('tenant.commerce.retryRefund', tableRows()[0]);
    pending.resolve({ status: 'processing' });
    await flush();
    expect(
      openModal().querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.disabled,
    ).toBe(true);
    await confirmModal();
    expect(api.refund).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ requestId: 'refund-pending' }),
    );
  });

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
    const amount = openModal().querySelector<HTMLInputElement>('.ant-input-number-input')!;
    const reason = openModal().querySelector<HTMLTextAreaElement>('textarea')!;
    expect(amount.value).toBe('3000');
    expect(reason.value).toBe('duplicate charge');
    expect(amount.disabled).toBe(true);
    expect(reason.disabled).toBe(true);
    await confirmModal();

    expect(api.refund).toHaveBeenCalledWith({
      amountCents: 3000,
      orderId: 'order-1',
      reason: 'duplicate charge',
      requestId: 'refund-pending',
    });
  });

  // 请求号在打开退款弹窗时生成；提交失败后再点确定沿用同一个，后端据此去重，不会退两次。
  it.each(['visible', 'reopened', 'hidden'])(
    'retries the same refund after failure while %s',
    async (state) => {
      vi.spyOn(globalThis.crypto, 'randomUUID')
        .mockReturnValueOnce('11111111-2222-3333-4444-555555555555')
        .mockReturnValueOnce('99999999-8888-7777-6666-555555555555');
      api.orders.mockResolvedValue({ items: [order({ status: 2 })], total: 1 });
      const pending = Promise.withResolvers<unknown>();
      api.refund.mockReturnValueOnce(pending.promise);
      await mountPage();

      await clickButton('tenant.commerce.refunds', tableRows()[0]);
      const modal = openModal();
      await typeInto(modal.querySelector<HTMLInputElement>('.ant-input-number-input')!, '1200');
      await typeInto(modal.querySelector<HTMLTextAreaElement>('textarea')!, 'Duplicate payment');
      await submitSlowRequest(modal);
      if (state !== 'visible') await collapseModal();
      if (state === 'reopened') await clickButton('tenant.commerce.refunds', tableRows()[0]);
      pending.reject(new Error('network'));
      await flush();
      if (state === 'hidden') await clickButton('tenant.commerce.refunds', tableRows()[0]);
      await confirmModal();

      expect(api.refund).toHaveBeenCalledTimes(2);
      const request = {
        amountCents: 1200,
        orderId: 'order-1',
        reason: 'Duplicate payment',
        requestId: '11111111222233334444555555555555',
      };
      expect(api.refund).toHaveBeenNthCalledWith(1, request);
      expect(api.refund).toHaveBeenNthCalledWith(2, request);
      expect(appErrors).toHaveLength(1);
    },
  );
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
