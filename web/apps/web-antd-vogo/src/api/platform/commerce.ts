import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { EXTERNAL_REQUEST_TIMEOUT } from '#/api/external-request';
import { requestClient } from '#/api/request';

export namespace CommerceApi {
  export interface Order {
    id: string;
    orderNo: string;
    tenantId: string;
    tenantName: string;
    packageId: string;
    packageName: string;
    subject: string;
    amountCents: number;
    currency: string;
    months: number;
    status: number;
    payMethod: string;
    /** 支付渠道类型名，后端按界面语言翻译；未支付的订单为空 */
    payMethodTypeName: string;
    /** platform 平台建单，renewal 租户在「我的套餐」申请的续费 */
    orderType: 'platform' | 'renewal';
    /** 已支付且还有可开票金额 */
    canInvoice: boolean;
    /** 已支付且还有未退款金额；已开票的部分要先驳回或作废发票才能退 */
    canRefund: boolean;
    paidAt: string;
    createdAt: string;
  }

  export interface BatchCloseItem {
    orderId: string;
    /** 0 处理失败，2 已付款，3 已关闭。 */
    status: 0 | 2 | 3;
    reason: string;
  }

  export interface Payment {
    id: string;
    tenantId: string;
    orderId: string;
    orderNo: string;
    provider: string;
    /** 支付渠道类型名，后端按界面语言翻译 */
    providerTypeName: string;
    /** 渠道交易号；后台手工确认的收款为登记的收款凭证号 */
    providerTradeNo: string;
    amountCents: number;
    status: string;
    paidAt: string;
    createdAt: string;
    /** 以下三项只在后台手工确认收款时有值 */
    remark: string;
    confirmedByName: string;
    confirmedAt: string;
  }

  /** 后台确认收款：voucherNo 去首尾空格后 1-128 个字符，remark 不超过 500 个字符 */
  export interface OrderPayParams {
    orderId: string;
    provider: string;
    remark?: string;
    voucherNo: string;
  }

  export interface PaymentChannel {
    code: string;
    manualConfirm: boolean;
    name: string;
  }

  export interface PaymentConfig {
    alipayPublicKeyConfigured: boolean;
    apiV3KeyConfigured: boolean;
    appAuthTokenConfigured: boolean;
    appId: string;
    baseUrl: string;
    callbackSecretConfigured: boolean;
    code: string;
    enabled: boolean;
    gatewayUrl: string;
    manualConfirm: boolean;
    mchId: string;
    merchantPrivateKeyConfigured: boolean;
    merchantSerialNo: string;
    name: string;
    notifyUrl: string;
    platformPublicKeyConfigured: boolean;
    privateKeyConfigured: boolean;
    /** 渠道类型名，后端按界面语言翻译；name 是平台填写、给客户看的渠道名称 */
    typeName: string;
  }

  export interface PaymentConfigSaveParams {
    alipayPublicKey?: string;
    apiV3Key?: string;
    appAuthToken?: string;
    appId?: string;
    baseUrl?: string;
    callbackSecret?: string;
    code: string;
    enabled: boolean;
    gatewayUrl?: string;
    manualConfirm: boolean;
    mchId?: string;
    merchantPrivateKey?: string;
    merchantSerialNo?: string;
    name?: string;
    notifyUrl?: string;
    platformPublicKey?: string;
    privateKey?: string;
  }

  export type RefundStatus = 'abnormal' | 'closed' | 'pending' | 'processing' | 'success';

  export interface Refund {
    provider: string;
    /** 原支付渠道类型名，后端按界面语言翻译 */
    providerTypeName: string;
    providerRefundNo: string;
    lastErrorCode: string;
    /** 最近一次查询渠道结果失败的说明，后端按界面语言翻译；没有失败时为空 */
    lastError: string;
    id: string;
    tenantId: string;
    orderId: string;
    orderNo: string;
    amountCents: number;
    status: RefundStatus;
    reason: string;
    refundedAt: string;
    createdAt: string;
  }

  export interface RefundCreateParams {
    amountCents: number;
    orderId: string;
    reason: string;
    requestId: string;
  }

  export interface Invoice {
    id: string;
    tenantId: string;
    tenantName: string;
    orderId: string;
    orderNo: string;
    title: string;
    taxNo: string;
    invoiceNo: string;
    amountCents: number;
    status: string;
    remark: string;
    attachmentId: string;
    fileUrl: string;
    issuedAt: string;
    createdAt: string;
  }

  export interface Contract {
    id: string;
    tenantId: string;
    tenantName: string;
    orderId: string;
    orderNo: string;
    name: string;
    attachmentId: string;
    attachmentUrl: string;
    status: string;
    remark: string;
    reviewedAt: string;
    archivedAt: string;
    createdAt: string;
  }
}

export async function getCommerceOrderListApi(params: ListOrder & Record<string, any>) {
  return requestClient.get<{ items: CommerceApi.Order[]; total: number }>(
    '/admin/platform/commerce/order/list',
    { params },
  );
}

export async function createCommerceOrderApi(data: Record<string, any>) {
  return requestClient.post<{ amountCents: number; id: string; orderNo: string }>(
    '/admin/platform/commerce/order/create',
    data,
  );
}

/** Close a pending order. Official channels close their trade first; status 2 means the channel had already been paid. */
export async function closeCommerceOrderApi(orderId: string) {
  return requestClient.post<{ expireAt: string; orderId: string; status: number }>(
    '/admin/platform/commerce/order/close',
    { orderId },
    { timeout: EXTERNAL_REQUEST_TIMEOUT },
  );
}

export async function batchCloseCommerceOrdersApi(ids: string[]) {
  // 后端在 90 秒后停止发起下一笔，预留最后一笔关单、查单和履约的时间。
  return requestClient.post<{ items: CommerceApi.BatchCloseItem[] }>(
    '/admin/platform/commerce/order/batch-close',
    { ids },
    { timeout: 180_000 },
  );
}

/** 款项到账后登记收款凭证并确认订单收款，不向任何第三方发起请求 */
export async function payCommerceOrderApi(data: CommerceApi.OrderPayParams) {
  return requestClient.post<{ expireAt: string; orderId: string; status: number }>(
    '/admin/platform/commerce/order/pay',
    data,
  );
}

export async function getCommercePaymentChannelListApi() {
  return requestClient.get<{ items: CommerceApi.PaymentChannel[] }>(
    '/admin/platform/commerce/payment/channel-list',
  );
}

export async function getCommercePaymentConfigApi() {
  return requestClient.get<{ items: CommerceApi.PaymentConfig[] }>(
    '/admin/platform/commerce/payment/config',
  );
}

export async function updateCommercePaymentConfigApi(data: CommerceApi.PaymentConfigSaveParams) {
  return requestClient.post('/admin/platform/commerce/payment/config/update', data);
}

export async function getCommercePaymentListApi(params: ListOrder & Record<string, any>) {
  return requestClient.get<{ items: CommerceApi.Payment[]; total: number }>(
    '/admin/platform/commerce/payment/list',
    { params },
  );
}

export async function getCommerceRefundListApi(params: ListOrder & Record<string, any>) {
  return requestClient.get<{ items: CommerceApi.Refund[]; total: number }>(
    '/admin/platform/commerce/refund/list',
    { params },
  );
}

export async function createCommerceRefundApi(data: CommerceApi.RefundCreateParams) {
  return requestClient.post<{ id: string; status: CommerceApi.RefundStatus }>(
    '/admin/platform/commerce/refund/create',
    data,
    { timeout: EXTERNAL_REQUEST_TIMEOUT },
  );
}

export async function getCommerceInvoiceListApi(params: ListOrder & Record<string, any>) {
  return requestClient.get<{ items: CommerceApi.Invoice[]; total: number }>(
    '/admin/platform/commerce/invoice/list',
    { params },
  );
}

export async function applyCommerceInvoiceApi(data: Record<string, any>) {
  return requestClient.post('/admin/platform/commerce/invoice/apply', data);
}

export async function updateCommerceInvoiceStatusApi(data: Record<string, any>) {
  return requestClient.post('/admin/platform/commerce/invoice/status', data);
}

export async function getCommerceContractListApi(params: ListOrder & Record<string, any>) {
  return requestClient.get<{ items: CommerceApi.Contract[]; total: number }>(
    '/admin/platform/commerce/contract/list',
    { params },
  );
}

export async function createCommerceContractApi(data: CreatePayload<Record<string, any>>) {
  return requestClient.post('/admin/platform/commerce/contract/create', data);
}

export async function updateCommerceContractApi(data: UpdatePayload<Record<string, any>>) {
  return requestClient.post('/admin/platform/commerce/contract/update', data);
}

export async function updateCommerceContractStatusApi(data: Record<string, any>) {
  return requestClient.post('/admin/platform/commerce/contract/status', data);
}

export async function batchReviewCommerceContractsApi(ids: string[]) {
  return requestClient.post('/admin/platform/commerce/contract/batch-review', { ids });
}
