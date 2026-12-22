import type { CommerceApi } from '#/api/platform/commerce';

import { computed } from 'vue';

import { $t } from '#/locales';

/** 线下收款渠道：没有第三方交易，收款确认即登记凭证，退款需线下退回后登记。 */
export const OFFLINE_PROVIDER = 'offline';

export interface StatusTag {
  color: string;
  text: string;
}

/** 从退款记录重试时传入原请求号，从订单发起时由弹窗创建请求号。 */
export interface RefundTarget {
  amountCents: number;
  offline: boolean;
  orderId: string;
  reason: string;
  requestId?: string;
  tenantId: string;
}

/** 订单、发票、合同状态的标签颜色和文字，随界面语言变化。 */
export function useCommerceStatusMaps() {
  const orderStatusMap = computed<Record<number, StatusTag>>(() => ({
    1: { color: 'orange', text: $t('tenant.commerce.paymentPending') },
    2: { color: 'green', text: $t('tenant.commerce.paid') },
    3: { color: 'default', text: $t('tenant.commerce.close') },
  }));
  const orderTypeMap = computed<Record<string, StatusTag>>(() => ({
    platform: { color: 'default', text: $t('tenant.commerce.orderTypePlatform') },
    renewal: { color: 'blue', text: $t('tenant.commerce.orderTypeRenewal') },
  }));
  const invoiceStatusMap = computed<Record<string, StatusTag>>(() => ({
    applied: { color: 'orange', text: $t('tenant.commerce.invoiceApplied') },
    issued: { color: 'green', text: $t('tenant.commerce.invoiceIssued') },
    rejected: { color: 'red', text: $t('tenant.commerce.invoiceRejected') },
    voided: { color: 'default', text: $t('tenant.commerce.invoiceVoided') },
  }));
  const contractStatusMap = computed<Record<string, StatusTag>>(() => ({
    approved: { color: 'green', text: $t('tenant.commerce.statusApproved') },
    archived: { color: 'default', text: $t('tenant.commerce.statusArchived') },
    draft: { color: 'default', text: $t('tenant.commerce.draft') },
    rejected: { color: 'red', text: $t('tenant.commerce.invoiceRejected') },
    reviewing: { color: 'orange', text: $t('tenant.commerce.statusReviewing') },
    signed: { color: 'blue', text: $t('tenant.commerce.signed') },
  }));
  return { contractStatusMap, invoiceStatusMap, orderStatusMap, orderTypeMap };
}

export function refundStatusHint(refund: CommerceApi.Refund): string {
  if (refund.lastError) return refund.lastError;
  if (refund.provider === OFFLINE_PROVIDER && refund.status === 'success') {
    return $t('tenant.commerce.offlineRefundRecorded');
  }
  return $t(`tenant.commerce.refundResult.${refund.status}`);
}

export function refundStatusColor(status: CommerceApi.RefundStatus): string {
  const colors = {
    pending: 'default',
    processing: 'processing',
    success: 'success',
    closed: 'default',
    abnormal: 'error',
  };
  return colors[status];
}

export function money(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

export function hasAttachmentId(attachmentId?: string): boolean {
  return Boolean(attachmentId && attachmentId !== '0');
}
