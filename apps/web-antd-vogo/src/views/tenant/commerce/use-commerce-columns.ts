import { computed } from 'vue';

import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

/** 订阅订单页五个页签的表格列。 */
export function useCommerceColumns() {
  const orderColumns = computed(() => [
    {
      fixed: 'left' as const,
      dataIndex: 'orderNo',
      title: $t('tenant.commerce.orderNo'),
      width: LIST_WIDTH.orderNo,
    },
    { dataIndex: 'orderType', title: $t('tenant.commerce.orderType'), width: 120 },
    { dataIndex: 'tenantName', title: $t('tenant.common.tenant'), width: LIST_WIDTH.tenantName },
    { dataIndex: 'packageName', title: $t('tenant.common.package'), width: LIST_WIDTH.packageName },
    {
      dataIndex: 'amountCents',
      align: 'right' as const,
      title: $t('tenant.commerce.amount'),
      width: 110,
    },
    { align: 'right' as const, dataIndex: 'months', title: $t('tenant.common.month'), width: 90 },
    { dataIndex: 'status', title: $t('tenant.common.status'), width: LIST_WIDTH.status },
    {
      customRender: renderDateTimeCell,
      dataIndex: 'createdAt',
      title: $t('tenant.common.createdAt'),
      width: LIST_WIDTH.dateTime,
    },
    createActionColumn(3, 220),
  ]);

  const invoiceColumns = computed(() => [
    {
      fixed: 'left' as const,
      dataIndex: 'tenantName',
      ellipsis: true,
      title: $t('tenant.common.tenant'),
      width: LIST_WIDTH.tenantName,
    },
    { dataIndex: 'orderNo', title: $t('tenant.commerce.orderNo'), width: LIST_WIDTH.orderNo },
    { dataIndex: 'title', ellipsis: true, title: $t('tenant.commerce.invoiceTitle'), width: 240 },
    { dataIndex: 'invoiceNo', title: $t('tenant.commerce.invoiceNo'), width: LIST_WIDTH.invoiceNo },
    {
      dataIndex: 'amountCents',
      align: 'right' as const,
      title: $t('tenant.commerce.amount'),
      width: 110,
    },
    { dataIndex: 'fileUrl', title: $t('tenant.commerce.electronicFile'), width: 130 },
    {
      customRender: renderDateTimeCell,
      dataIndex: 'issuedAt',
      title: $t('tenant.commerce.invoiceIssuedAt'),
      width: LIST_WIDTH.dateTime,
    },
    { dataIndex: 'status', title: $t('tenant.common.status'), width: LIST_WIDTH.status },
    createActionColumn(3),
  ]);

  const contractColumns = computed(() => [
    {
      fixed: 'left' as const,
      dataIndex: 'tenantName',
      ellipsis: true,
      title: $t('tenant.common.tenant'),
      width: LIST_WIDTH.tenantName,
    },
    { dataIndex: 'orderNo', title: $t('tenant.commerce.orderNo'), width: LIST_WIDTH.orderNo },
    {
      dataIndex: 'name',
      ellipsis: true,
      title: $t('tenant.commerce.contractName'),
      width: LIST_WIDTH.name,
    },
    { dataIndex: 'attachmentUrl', title: $t('tenant.commerce.attachment'), width: 120 },
    {
      customRender: renderDateTimeCell,
      dataIndex: 'reviewedAt',
      title: $t('tenant.commerce.reviewedAt'),
      width: LIST_WIDTH.dateTime,
    },
    {
      customRender: renderDateTimeCell,
      dataIndex: 'archivedAt',
      title: $t('tenant.commerce.archivedAt'),
      width: LIST_WIDTH.dateTime,
    },
    { dataIndex: 'status', title: $t('tenant.common.status'), width: LIST_WIDTH.status },
    createActionColumn(3, 220),
  ]);

  const paymentColumns = computed(() => [
    {
      fixed: 'left' as const,
      dataIndex: 'orderNo',
      title: $t('tenant.commerce.orderNo'),
      width: LIST_WIDTH.orderNo,
    },
    { dataIndex: 'provider', title: $t('tenant.commerce.channel'), width: 120 },
    {
      dataIndex: 'providerTradeNo',
      title: $t('tenant.commerce.channelTransaction'),
      width: 300,
    },
    {
      dataIndex: 'amountCents',
      align: 'right' as const,
      title: $t('tenant.commerce.amount'),
      width: 120,
    },
    {
      customRender: renderDateTimeCell,
      dataIndex: 'paidAt',
      title: $t('tenant.commerce.paidAt'),
      width: LIST_WIDTH.dateTime,
    },
    {
      dataIndex: 'confirmedByName',
      title: $t('tenant.commerce.confirmedBy'),
      width: LIST_WIDTH.actor,
    },
    {
      customRender: (cell: { text?: string }) => renderDateTimeCell(cell) || '-',
      dataIndex: 'confirmedAt',
      title: $t('tenant.commerce.confirmedAt'),
      width: LIST_WIDTH.dateTime,
    },
    { dataIndex: 'remark', title: $t('tenant.common.remark'), width: 220 },
    { dataIndex: 'status', title: $t('tenant.common.status'), width: LIST_WIDTH.status },
  ]);

  const refundColumns = computed(() => [
    {
      fixed: 'left' as const,
      dataIndex: 'orderNo',
      title: $t('tenant.commerce.orderNo'),
      width: LIST_WIDTH.orderNo,
    },
    {
      dataIndex: 'amountCents',
      align: 'right' as const,
      title: $t('tenant.commerce.refundAmount'),
      width: 140,
    },
    { dataIndex: 'reason', title: $t('tenant.commerce.reason'), width: 260 },
    {
      customRender: renderDateTimeCell,
      dataIndex: 'refundedAt',
      title: $t('tenant.commerce.refundedAt'),
      width: LIST_WIDTH.dateTime,
    },
    { dataIndex: 'status', title: $t('tenant.common.status'), width: LIST_WIDTH.status },
    createActionColumn(1, 120),
  ]);

  return { contractColumns, invoiceColumns, orderColumns, paymentColumns, refundColumns };
}
