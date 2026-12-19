import type { ListOrder } from '#/api/core/list';

import { requestClient } from '#/api/request';

/** 我的套餐：普通租户查看本租户的套餐、到期、配额和订单，申请续费。租户由登录凭证决定。 */
export namespace SubscriptionApi {
  /** active 正常、expiring 7 天内到期、expired 已过期（只读）、grace 宽限期（只读）、disabled 已停用 */
  export type Lifecycle = 'active' | 'disabled' | 'expired' | 'expiring' | 'grace';

  export interface Module {
    icon: string;
    name: string;
    title: string;
  }

  /** limit 为 0 表示不限制；rate_limit_scale 是倍率，没有用量 */
  export interface Quota {
    currentUsage: number;
    key: 'max_storage' | 'max_users' | 'rate_limit_scale';
    limit: number;
    percent: number;
    warnLevel: string;
  }

  /** 金额由服务端按套餐单月价格乘月数计算 */
  export interface RenewalOption {
    amountCents: number;
    months: number;
  }

  export interface PendingRenewal {
    amountCents: number;
    createdAt: string;
    currency: string;
    id: string;
    months: number;
    orderNo: string;
  }

  export interface Overview {
    currency: string;
    /** UTC RFC3339；空表示长期有效 */
    expireAt: string;
    graceDays: number;
    graceEndsAt: string;
    lifecycle: Lifecycle;
    modules: Module[];
    monthlyPriceCents: number;
    offlinePaymentInstruction: string;
    packageId: string;
    packageName: string;
    pendingRenewal: null | PendingRenewal;
    quotas: Quota[];
    readOnly: boolean;
    /** 长期有效时为 null，已过期为 0 */
    remainingDays: null | number;
    renewalOptions: RenewalOption[];
    status: number;
    tenantId: string;
    tenantName: string;
  }

  export interface Order {
    amountCents: number;
    createdAt: string;
    currency: string;
    id: string;
    months: number;
    orderNo: string;
    orderType: 'platform' | 'renewal';
    packageName: string;
    paidAt: string;
    payMethod: string;
    /** 支付渠道类型名，后端按界面语言翻译；未支付的订单为空 */
    payMethodTypeName: string;
    /** 1 待支付、2 已支付、3 已关闭 */
    status: number;
    subject: string;
  }

  export interface OrderListParams extends ListOrder {
    page: number;
    pageSize: number;
    /** 0 全部 */
    status?: number;
  }

  export interface RenewResult {
    amountCents: number;
    months: number;
    orderId: string;
    orderNo: string;
  }

  /** status 为 3 表示已关闭，为 2 表示渠道已付款、已按付款确认 */
  export interface CancelResult {
    orderId: string;
    status: number;
  }
}

/** 查看本租户的套餐、到期和配额 */
export async function getSubscriptionOverviewApi() {
  return requestClient.get<SubscriptionApi.Overview>('/admin/subscription/overview');
}

/** 查看本租户的订单 */
export async function getSubscriptionOrderListApi(params: SubscriptionApi.OrderListParams) {
  return requestClient.get<{ items: SubscriptionApi.Order[]; total: number }>(
    '/admin/subscription/order/list',
    { params },
  );
}

/** 申请续费：只传时长，金额由服务端计算 */
export async function renewSubscriptionApi(months: number) {
  return requestClient.post<SubscriptionApi.RenewResult>('/admin/subscription/renew', { months });
}

/** 取消本租户待支付的续费申请 */
export async function cancelSubscriptionOrderApi(orderId: string) {
  return requestClient.post<SubscriptionApi.CancelResult>('/admin/subscription/order/cancel', {
    orderId,
  });
}
