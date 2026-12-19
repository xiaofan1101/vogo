<script lang="ts" setup>
import type { CommerceApi } from '#/api/platform/commerce';
import type { TenantPackageApi } from '#/api/tenant/package';
import type { TenantApi } from '#/api/tenant/tenant';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  applyCommerceInvoiceApi,
  closeCommerceOrderApi,
  createCommerceOrderApi,
  createCommerceRefundApi,
  getCommerceContractListApi,
  getCommerceInvoiceListApi,
  getCommerceOrderListApi,
  getCommercePaymentChannelListApi,
  getCommercePaymentListApi,
  getCommerceRefundListApi,
  payCommerceOrderApi,
  saveCommerceContractApi,
  updateCommerceContractStatusApi,
  updateCommerceInvoiceStatusApi,
} from '#/api/platform/commerce';
import { signAttachmentUrlApi } from '#/api/system/attachment';
import { getTenantPackageListApi } from '#/api/tenant/package';
import { getTenantListApi } from '#/api/tenant/tenant';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { isWebUrl } from '#/utils/web-url';

import { hasContractAttachment, useCommerceBatch } from './use-commerce-batch';

defineOptions({ name: 'TenantCommerce' });

const { hasAccessByCodes } = useAccess();
const { listExport, setListExport } = useListExport();
const activeTab = ref('orders');
const loading = ref(false);
const tenantOptions = ref<TenantApi.Item[]>([]);
const packageOptions = ref<TenantPackageApi.Item[]>([]);
const filters = reactive({
  orderNo: '',
  status: undefined as number | undefined,
  tenantId: undefined as string | undefined,
});
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
  showSizeChanger: true,
});

const {
  batch,
  clearSelection,
  closeResultOpen,
  closeResults,
  loadingAction,
  resultTitle,
  rowSelection,
  selectedIds,
} = useCommerceBatch(activeTab, loadData);

function handlePageChange(page: { current?: number; pageSize?: number }) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? pagination.pageSize;
  void loadData();
}

const orders = ref<CommerceApi.Order[]>([]);
const payments = ref<CommerceApi.Payment[]>([]);
const paymentChannels = ref<CommerceApi.PaymentChannel[]>([]);
const refunds = ref<CommerceApi.Refund[]>([]);
const invoices = ref<CommerceApi.Invoice[]>([]);
const contracts = ref<CommerceApi.Contract[]>([]);

const orderOpen = ref(false);
const orderForm = reactive({
  months: 12,
  packageId: undefined as string | undefined,
  subject: '',
  tenantId: undefined as string | undefined,
  unitAmountCents: 0,
});

const invoiceOpen = ref(false);
const invoiceForm = reactive({
  orderId: '',
  remark: '',
  taxNo: '',
  title: '',
});

const refundOpen = ref(false);
const refundForm = reactive({
  amountCents: 0,
  orderId: '',
  reason: '',
  requestId: '',
});

// 线下收款渠道：没有第三方交易，收款确认即登记凭证，退款需线下退回后登记。
const OFFLINE_PROVIDER = 'offline';

const refundOffline = ref(false);

const payOpen = ref(false);
const paying = ref(false);
const payForm = reactive({
  orderId: '',
  orderNo: '',
  provider: '',
  remark: '',
  voucherNo: '',
});
const invoiceStatusOpen = ref(false);
const invoiceStatusForm = reactive({
  attachmentId: '',
  fileUrl: '',
  id: '',
  invoiceNo: '',
  remark: '',
  status: '',
});

const contractOpen = ref(false);
const contractForm = reactive({
  attachmentUrl: '',
  name: '',
  orderId: '',
  remark: '',
  status: 'draft',
});

const orderStatusMap = computed<Record<number, { color: string; text: string }>>(() => ({
  1: { color: 'orange', text: $t('tenant.commerce.paymentPending') },
  2: { color: 'green', text: $t('tenant.commerce.paid') },
  3: { color: 'default', text: $t('tenant.commerce.close') },
}));

const orderTypeMap = computed<Record<string, { color: string; text: string }>>(() => ({
  platform: { color: 'default', text: $t('tenant.commerce.orderTypePlatform') },
  renewal: { color: 'blue', text: $t('tenant.commerce.orderTypeRenewal') },
}));

const invoiceStatusMap = computed<Record<string, { color: string; text: string }>>(() => ({
  applied: { color: 'orange', text: $t('tenant.commerce.invoiceApplied') },
  issued: { color: 'green', text: $t('tenant.commerce.invoiceIssued') },
  rejected: { color: 'red', text: $t('tenant.commerce.invoiceRejected') },
  voided: { color: 'default', text: $t('tenant.commerce.invoiceVoided') },
}));

const contractStatusMap = computed<Record<string, { color: string; text: string }>>(() => ({
  approved: { color: 'green', text: $t('tenant.commerce.statusApproved') },
  archived: { color: 'default', text: $t('tenant.commerce.statusArchived') },
  draft: { color: 'default', text: $t('tenant.commerce.draft') },
  rejected: { color: 'red', text: $t('tenant.commerce.invoiceRejected') },
  reviewing: { color: 'orange', text: $t('tenant.commerce.statusReviewing') },
  signed: { color: 'blue', text: $t('tenant.commerce.signed') },
}));

const manualPaymentChannels = computed(() =>
  paymentChannels.value.filter((channel) => channel.manualConfirm),
);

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

function refundStatusHint(refund: CommerceApi.Refund): string {
  if (refund.lastError) return refund.lastError;
  if (refund.provider === OFFLINE_PROVIDER && refund.status === 'success') {
    return $t('tenant.commerce.offlineRefundRecorded');
  }
  return $t(`tenant.commerce.refundResult.${refund.status}`);
}

function refundStatusColor(status: CommerceApi.RefundStatus) {
  const colors = {
    pending: 'default',
    processing: 'processing',
    success: 'success',
    closed: 'default',
    abnormal: 'error',
  };
  return colors[status];
}

function money(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

function hasAttachmentId(attachmentId?: string): boolean {
  return Boolean(attachmentId && attachmentId !== '0');
}

function resetPagination() {
  pagination.current = 1;
  pagination.total = 0;
}

async function loadOptions() {
  const [tenantRes, packageRes, channelRes] = await Promise.all([
    hasAccessByCodes(['tenant:list'])
      ? getTenantListApi({ page: 1, pageSize: 1000 })
      : { items: [] },
    hasAccessByCodes(['tenant:package:list'])
      ? getTenantPackageListApi({ page: 1, pageSize: 1000 })
      : { items: [] },
    hasAccessByCodes(['tenant:commerce:pay']) ? getCommercePaymentChannelListApi() : { items: [] },
  ]);
  tenantOptions.value = tenantRes.items;
  packageOptions.value = packageRes.items;
  paymentChannels.value = channelRes.items;
}

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const params = {
      orderNo: activeTab.value === 'orders' ? applied.value.orderNo || undefined : undefined,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: activeTab.value === 'orders' ? applied.value.status : undefined,
      tenantId: applied.value.tenantId,
    };
    switch (activeTab.value) {
      case 'invoices': {
        const res = await getCommerceInvoiceListApi(params);
        if (!sortRequest.accept()) return;
        setListExport('invoice', params, res);
        invoices.value = res.items;
        pagination.total = res.total;

        break;
      }
      case 'orders': {
        const res = await getCommerceOrderListApi(params);
        if (!sortRequest.accept()) return;
        setListExport('order', params, res);
        orders.value = res.items;
        pagination.total = res.total;

        break;
      }
      case 'payments': {
        const res = await getCommercePaymentListApi(params);
        if (!sortRequest.accept()) return;
        setListExport('payment', params, res);
        payments.value = res.items;
        pagination.total = res.total;

        break;
      }
      case 'refunds': {
        const res = await getCommerceRefundListApi(params);
        if (!sortRequest.accept()) return;
        setListExport('refund', params, res);
        refunds.value = res.items;
        pagination.total = res.total;

        break;
      }
      default: {
        const res = await getCommerceContractListApi(params);
        if (!sortRequest.accept()) return;
        setListExport('contract', params, res);
        contracts.value = res.items;
        pagination.total = res.total;
      }
    }
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

function handleTabChange() {
  sorting.reset(true);
  clearSelection();
  listExport.value = undefined;
  resetPagination();
  loadData();
}

const { sorting, applied, refresh, apply } = useListQuery({
  clearSelection,
  filters: () => filters,
  load: loadData,
  pagination,
});

function handleSearch() {
  apply();
  resetPagination();
  loadData();
}

function handleReset() {
  sorting.reset();
  filters.orderNo = '';
  filters.status = undefined;
  filters.tenantId = undefined;
  handleSearch();
}

async function handleCreateOrder() {
  await createCommerceOrderApi(orderForm);
  message.success($t('tenant.commerce.orderCreated'));
  orderOpen.value = false;
  await refresh();
}

function openInvoice(order: CommerceApi.Order) {
  invoiceForm.orderId = order.id;
  invoiceForm.title = order.tenantName;
  invoiceForm.taxNo = '';
  invoiceForm.remark = '';
  invoiceOpen.value = true;
}

function openRefund(order: CommerceApi.Order) {
  refundOffline.value = order.payMethod === OFFLINE_PROVIDER;
  refundForm.orderId = order.id;
  refundForm.amountCents = order.amountCents;
  refundForm.reason = '';
  refundForm.requestId = globalThis.crypto.randomUUID().replaceAll('-', '');
  refundOpen.value = true;
}

function retryRefund(refund: CommerceApi.Refund) {
  refundOffline.value = refund.provider === OFFLINE_PROVIDER;
  refundForm.orderId = refund.orderId;
  refundForm.amountCents = refund.amountCents;
  refundForm.reason = refund.reason;
  refundForm.requestId = refund.id;
  refundOpen.value = true;
}

async function handleRefund() {
  if (refundForm.amountCents <= 0) {
    message.warning($t('tenant.commerce.validateRefundAmount'));
    return;
  }
  const result = await createCommerceRefundApi(refundForm);
  if (result.status === 'success') {
    message.success(
      refundOffline.value
        ? $t('tenant.commerce.offlineRefundRecorded')
        : $t('tenant.commerce.refundSucceeded'),
    );
  } else {
    message.info($t(`tenant.commerce.refundResult.${result.status}`));
  }
  refundOpen.value = false;
  await refresh();
}

async function handleInvoiceApply() {
  await applyCommerceInvoiceApi(invoiceForm);
  message.success($t('tenant.commerce.invoiceApplySubmitted'));
  invoiceOpen.value = false;
  await refresh();
}

function openInvoiceStatus(invoice: CommerceApi.Invoice, status: string) {
  invoiceStatusForm.attachmentId = status === 'issued' ? invoice.attachmentId : '';
  invoiceStatusForm.fileUrl = status === 'issued' ? invoice.fileUrl : '';
  invoiceStatusForm.id = invoice.id;
  invoiceStatusForm.invoiceNo = status === 'issued' ? invoice.invoiceNo : '';
  invoiceStatusForm.remark = '';
  invoiceStatusForm.status = status;
  invoiceStatusOpen.value = true;
}

async function handleInvoiceStatus() {
  if (invoiceStatusForm.status === 'issued' && !invoiceStatusForm.invoiceNo.trim()) {
    message.warning($t('tenant.commerce.validateInvoiceNo'));
    return;
  }
  await updateCommerceInvoiceStatusApi(invoiceStatusForm);
  message.success($t('tenant.commerce.invoiceStatusUpdated'));
  invoiceStatusOpen.value = false;
  await refresh();
}

async function handleInvoiceFile(invoice: CommerceApi.Invoice) {
  if (hasAttachmentId(invoice.attachmentId)) {
    const data = await signAttachmentUrlApi(invoice.attachmentId);
    globalThis.open(data.url, '_blank', 'noopener,noreferrer');
    return;
  }
  if (isWebUrl(invoice.fileUrl)) {
    globalThis.open(invoice.fileUrl, '_blank', 'noopener,noreferrer');
  }
}

function openContract(order: CommerceApi.Order) {
  contractForm.orderId = order.id;
  contractForm.name = $t('tenant.commerce.contractDefaultName', {
    package: order.packageName,
    tenant: order.tenantName,
  });
  contractForm.attachmentUrl = '';
  contractForm.status = 'draft';
  contractForm.remark = '';
  contractOpen.value = true;
}

async function handleContractSave() {
  await saveCommerceContractApi(contractForm);
  message.success($t('tenant.commerce.contractSaved'));
  contractOpen.value = false;
  await refresh();
}

function updateContractStatus(contract: CommerceApi.Contract, status: string) {
  if (status === 'reviewing' && !hasContractAttachment(contract)) {
    message.warning($t('tenant.commerce.saveAttachmentFirst'));
    return;
  }
  const targetText = contractStatusMap.value[status]?.text || status;
  Modal.confirm({
    content: $t('tenant.commerce.confirmContractTransition', {
      name: contract.name,
      status: targetText,
    }),
    title: $t('tenant.commerce.contractTransition'),
    async onOk() {
      await updateCommerceContractStatusApi({ id: contract.id, status });
      message.success($t('tenant.commerce.contractStatusUpdated'));
      await refresh();
    },
  });
}

function openPay(order: CommerceApi.Order) {
  const channels = manualPaymentChannels.value;
  const defaultChannel =
    channels.find((channel) => channel.code === OFFLINE_PROVIDER) ?? channels[0];
  if (!defaultChannel) {
    message.warning($t('tenant.commerce.noManualChannel'));
    return;
  }
  payForm.orderId = order.id;
  payForm.orderNo = order.orderNo;
  payForm.provider = defaultChannel.code;
  payForm.voucherNo = '';
  payForm.remark = '';
  payOpen.value = true;
}

function handleCloseOrder(order: CommerceApi.Order) {
  Modal.confirm({
    content: $t('tenant.commerce.closeOrderConfirm', { orderNo: order.orderNo }),
    title: $t('tenant.commerce.closeOrder'),
    async onOk() {
      const result = await closeCommerceOrderApi(order.id);
      message.success(
        result.status === 2
          ? $t('tenant.commerce.closeOrderPaid')
          : $t('tenant.commerce.closeOrderSuccess'),
      );
      await refresh();
    },
  });
}

async function handlePay() {
  if (!payForm.provider) {
    message.warning($t('tenant.commerce.selectPaymentChannel'));
    return;
  }
  const voucherNo = payForm.voucherNo.trim();
  if (!voucherNo) {
    message.warning($t('tenant.commerce.validateVoucherNo'));
    return;
  }
  paying.value = true;
  try {
    await payCommerceOrderApi({
      orderId: payForm.orderId,
      provider: payForm.provider,
      remark: payForm.remark.trim(),
      voucherNo,
    });
    message.success($t('tenant.commerce.paymentConfirmSuccess'));
    payOpen.value = false;
    await refresh();
  } finally {
    paying.value = false;
  }
}

onMounted(async () => {
  // 等选项时表格就显示加载中，免得先闪出空表和「共 0 条」。
  loading.value = true;
  try {
    await loadOptions();
  } finally {
    loading.value = false;
  }
  await loadData();
});

function handleDataViewChange() {
  sorting.reset(true);
  listExport.value = undefined;
  pagination.current = 1;
  void refresh();
}

useFieldAccess('tenant:order');
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('tenant.commerce.title')"
    resource="tenant:order"
    :resources="['tenant:order', 'tenant:contract', 'tenant:invoice']"
    @restored="refresh"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('tenant.common.tenant')" data-field="tenantId" data-field-query>
          <a-select
            v-model:value="filters.tenantId"
            :style="{ width: '180px' }"
            allow-clear
            :placeholder="$t('tenant.commerce.selectTenant')"
          >
            <a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">
              {{ tenant.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item
          v-if="activeTab === 'orders'"
          :label="$t('tenant.commerce.orderNo')"
          data-field="orderNo"
          data-field-query
        >
          <a-input
            v-model:value="filters.orderNo"
            allow-clear
            :placeholder="$t('tenant.commerce.orderNoPlaceholder')"
          />
        </a-form-item>
        <a-form-item
          v-if="activeTab === 'orders'"
          :label="$t('tenant.common.status')"
          data-field="status"
          data-field-query
        >
          <a-select
            v-model:value="filters.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('tenant.commerce.orderStatus')"
          >
            <a-select-option :value="1">
              {{ $t('tenant.commerce.paymentPending') }}
            </a-select-option>
            <a-select-option :value="2">{{ $t('tenant.commerce.paid') }}</a-select-option>
            <a-select-option :value="3">{{ $t('tenant.commerce.close') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #batch>
      <TableBatchActions
        :actions="batch.actions"
        :busy="loading"
        :loading-action="loadingAction"
        :selected-count="selectedIds.length"
        @clear="clearSelection"
      />
      <span v-if="batch.hint" class="text-sm text-muted-foreground" aria-live="polite">{{
        batch.hint
      }}</span>
    </template>
    <template #extra>
      <ListCreateButton v-access:code="'tenant:commerce:order'" @click="orderOpen = true">
        {{ $t('tenant.commerce.createOrder') }}
      </ListCreateButton>
    </template>
    <a-tabs v-model:active-key="activeTab" destroy-inactive-tab-pane @change="handleTabChange">
      <a-tab-pane key="orders" :tab="$t('tenant.commerce.orders')">
        <a-table
          :sorting="sorting"
          sort-resource="tenantOrder"
          :columns="orderColumns"
          data-field-resource="tenant:order"
          :data-source="orders"
          :loading="loading"
          :pagination="pagination"
          :scroll="{ x: 1200 }"
          row-key="id"
          :row-selection="rowSelection"
          @change="handlePageChange"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'amountCents'">
              {{ money(record.amountCents) }}
            </template>
            <template v-if="column.dataIndex === 'orderType'">
              <a-tag :color="orderTypeMap[record.orderType as string]?.color">
                {{ orderTypeMap[record.orderType as string]?.text ?? record.orderType }}
              </a-tag>
            </template>
            <template v-if="column.dataIndex === 'fileUrl'">
              <a-button
                v-if="isWebUrl(record.fileUrl) || hasAttachmentId(record.attachmentId)"
                size="small"
                type="link"
                @click="handleInvoiceFile(record)"
              >
                {{ $t('tenant.commerce.view') }}
              </a-button>
              <span v-else>-</span>
            </template>
            <template v-if="column.dataIndex === 'status'">
              <a-tag :color="orderStatusMap[record.status as number]?.color">
                {{ orderStatusMap[record.status as number]?.text }}
              </a-tag>
            </template>
            <TableRowActions
              v-if="column.key === 'action'"
              :items="[
                {
                  key: 'openPay',
                  label: $t('tenant.commerce.confirmPayment'),
                  access: 'tenant:commerce:pay',
                  visible: Boolean(record.status === 1),
                  run: () => openPay(record),
                },
                {
                  key: 'handleCloseOrder',
                  label: $t('tenant.commerce.closeOrder'),
                  access: 'tenant:commerce:order',
                  visible: Boolean(record.status === 1),
                  danger: true,
                  run: () => handleCloseOrder(record),
                },
                {
                  key: 'openInvoice',
                  label: $t('tenant.commerce.applyInvoice'),
                  access: 'tenant:commerce:invoice',
                  visible: Boolean(record.status === 2),
                  run: () => openInvoice(record),
                },
                {
                  key: 'openContract',
                  label: $t('tenant.commerce.contract'),
                  access: 'tenant:commerce:contract',
                  run: () => openContract(record),
                },
                {
                  key: 'openRefund',
                  label: $t('tenant.commerce.refunds'),
                  access: 'tenant:commerce:pay',
                  visible: Boolean(record.status === 2),
                  run: () => openRefund(record),
                },
              ]"
            />
          </template>
        </a-table>
      </a-tab-pane>
      <a-tab-pane key="payments" :tab="$t('tenant.commerce.payments')">
        <a-table
          :sorting="sorting"
          sort-resource="tenantPayment"
          :scroll="{ x: 'max-content' }"
          :columns="paymentColumns"
          data-field-resource="tenant:payment"
          :data-source="payments"
          :loading="loading"
          :pagination="pagination"
          row-key="id"
          :row-selection="rowSelection"
          @change="handlePageChange"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'amountCents'">
              {{ money(record.amountCents) }}
            </template>
            <template v-if="column.dataIndex === 'provider'">
              {{ record.providerTypeName }}
            </template>
            <template v-if="column.dataIndex === 'confirmedAt'">
              {{ formatDateTime(record.confirmedAt) || '-' }}
            </template>
            <template v-if="['confirmedByName', 'remark'].includes(column.dataIndex as string)">
              {{ record[column.dataIndex as string] || '-' }}
            </template>
          </template>
        </a-table>
      </a-tab-pane>
      <a-tab-pane key="refunds" :tab="$t('tenant.commerce.refunds')">
        <a-table
          :sorting="sorting"
          sort-resource="tenantRefund"
          :scroll="{ x: 'max-content' }"
          :columns="refundColumns"
          data-field-resource="tenant:refund"
          :data-source="refunds"
          :loading="loading"
          :pagination="pagination"
          row-key="id"
          :row-selection="rowSelection"
          @change="handlePageChange"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'amountCents'">
              {{ money(record.amountCents) }}
            </template>
            <template v-if="column.dataIndex === 'status'">
              <a-tooltip :title="refundStatusHint(record as CommerceApi.Refund)">
                <a-tag :color="refundStatusColor(record.status)">
                  {{ $t(`tenant.commerce.refundStatus.${record.status}`) }}
                </a-tag>
              </a-tooltip>
            </template>
            <TableRowActions
              v-if="column.key === 'action'"
              :items="[
                {
                  key: 'retryRefund',
                  label: $t('tenant.commerce.retryRefund'),
                  access: 'tenant:commerce:pay',
                  visible: Boolean(record.status === 'pending'),
                  run: () => retryRefund(record),
                },
              ]"
            />
          </template>
        </a-table>
      </a-tab-pane>
      <a-tab-pane key="invoices" :tab="$t('tenant.commerce.fileInvoice')">
        <a-table
          :sorting="sorting"
          sort-resource="tenantInvoice"
          :columns="invoiceColumns"
          data-field-resource="tenant:invoice"
          :data-source="invoices"
          :loading="loading"
          :pagination="pagination"
          :scroll="{ x: 1200 }"
          row-key="id"
          :row-selection="rowSelection"
          @change="handlePageChange"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'amountCents'">
              {{ money(record.amountCents) }}
            </template>
            <template v-if="column.dataIndex === 'status'">
              <a-tag :color="invoiceStatusMap[record.status as string]?.color">
                {{ invoiceStatusMap[record.status as string]?.text || record.status }}
              </a-tag>
            </template>
            <TableRowActions
              v-if="column.key === 'action'"
              :items="[
                {
                  key: 'issue',
                  label: $t('tenant.commerce.issue'),
                  access: 'tenant:commerce:invoice',
                  visible: Boolean(record.status === 'applied'),
                  run: () => openInvoiceStatus(record, 'issued'),
                },
                {
                  key: 'reject',
                  label: $t('tenant.commerce.reject'),
                  access: 'tenant:commerce:invoice',
                  visible: Boolean(record.status === 'applied'),
                  run: () => openInvoiceStatus(record, 'rejected'),
                },
                {
                  key: 'void',
                  label: $t('tenant.commerce.void'),
                  access: 'tenant:commerce:invoice',
                  visible: Boolean(record.status === 'issued'),
                  run: () => openInvoiceStatus(record, 'voided'),
                },
              ]"
            />
          </template>
        </a-table>
      </a-tab-pane>
      <a-tab-pane key="contracts" :tab="$t('tenant.commerce.contracts')">
        <a-table
          :sorting="sorting"
          sort-resource="tenantContract"
          :columns="contractColumns"
          data-field-resource="tenant:contract"
          :data-source="contracts"
          :loading="loading"
          :pagination="pagination"
          :scroll="{ x: 1200 }"
          row-key="id"
          :row-selection="rowSelection"
          @change="handlePageChange"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'attachmentUrl'">
              <a
                v-if="isWebUrl(record.attachmentUrl)"
                :href="record.attachmentUrl"
                rel="noopener noreferrer"
                target="_blank"
              >
                {{ $t('tenant.commerce.view') }}
              </a>
              <span v-else>-</span>
            </template>
            <template v-if="column.dataIndex === 'status'">
              <a-tag :color="contractStatusMap[record.status as string]?.color">
                {{ contractStatusMap[record.status as string]?.text || record.status }}
              </a-tag>
            </template>
            <TableRowActions
              v-if="column.key === 'action'"
              :items="[
                {
                  key: 'review',
                  label: $t('tenant.commerce.review'),
                  access: 'tenant:commerce:contract',
                  visible: Boolean(record.status === 'draft' || record.status === 'rejected'),
                  run: () => updateContractStatus(record, 'reviewing'),
                },
                {
                  key: 'approve',
                  label: $t('tenant.commerce.approve'),
                  access: 'tenant:commerce:contract',
                  visible: Boolean(record.status === 'reviewing'),
                  run: () => updateContractStatus(record, 'approved'),
                },
                {
                  key: 'reject',
                  label: $t('tenant.commerce.reject'),
                  access: 'tenant:commerce:contract',
                  visible: Boolean(record.status === 'reviewing'),
                  run: () => updateContractStatus(record, 'rejected'),
                },
                {
                  key: 'sign',
                  label: $t('tenant.commerce.markSigned'),
                  access: 'tenant:commerce:contract',
                  visible: Boolean(record.status === 'approved'),
                  run: () => updateContractStatus(record, 'signed'),
                },
                {
                  key: 'archive',
                  label: $t('tenant.commerce.archive'),
                  access: 'tenant:commerce:contract',
                  visible: Boolean(record.status === 'approved' || record.status === 'signed'),
                  run: () => updateContractStatus(record, 'archived'),
                },
              ]"
            />
          </template>
        </a-table>
      </a-tab-pane>
    </a-tabs>

    <a-modal v-model:open="closeResultOpen" :title="resultTitle" :footer="null">
      <ul class="m-0 max-h-[50vh] list-none overflow-auto p-0">
        <li
          v-for="item in closeResults"
          :key="item.orderId"
          class="flex items-start justify-between gap-3 border-b py-2"
        >
          <span class="break-all">{{ item.orderNo }}</span>
          <a-tag v-if="item.status === 3">{{ $t('tenant.commerce.close') }}</a-tag>
          <a-tag v-else-if="item.status === 2" color="success">{{
            $t('tenant.commerce.paid')
          }}</a-tag>
          <span v-else class="text-destructive">{{
            item.reason || $t('tenant.common.failed')
          }}</span>
        </li>
      </ul>
    </a-modal>

    <a-modal
      centered
      v-model:open="orderOpen"
      :title="$t('tenant.commerce.createOrder')"
      @ok="handleCreateOrder"
    >
      <a-form layout="vertical">
        <a-form-item :label="$t('tenant.common.tenant')" required>
          <a-select
            v-model:value="orderForm.tenantId"
            :placeholder="$t('tenant.commerce.selectTenant')"
          >
            <a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">
              {{ tenant.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('tenant.common.package')" required>
          <a-select
            v-model:value="orderForm.packageId"
            :placeholder="$t('tenant.commerce.selectPackage')"
          >
            <a-select-option v-for="pkg in packageOptions" :key="pkg.id" :value="pkg.id">
              {{ pkg.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('tenant.common.month')" required>
          <a-input-number v-model:value="orderForm.months" :min="1" style="width: 100%" />
        </a-form-item>
        <a-form-item :label="$t('tenant.commerce.monthlyAmount')">
          <a-input-number v-model:value="orderForm.unitAmountCents" :min="0" style="width: 100%" />
        </a-form-item>
        <a-form-item :label="$t('tenant.commerce.orderSubject')">
          <a-input v-model:value="orderForm.subject" allow-clear />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      centered
      v-model:open="payOpen"
      :confirm-loading="paying"
      :title="$t('tenant.commerce.confirmPayment')"
      @ok="handlePay"
    >
      <a-alert
        class="mb-4"
        :message="$t('tenant.commerce.confirmPaymentHint')"
        show-icon
        type="info"
      />
      <a-form layout="vertical">
        <a-form-item :label="$t('tenant.commerce.orderNo')">
          <a-input v-model:value="payForm.orderNo" disabled />
        </a-form-item>
        <a-form-item :label="$t('tenant.commerce.paymentChannel')" required>
          <a-select
            v-model:value="payForm.provider"
            :placeholder="$t('tenant.commerce.selectPaymentChannel')"
          >
            <a-select-option
              v-for="channel in manualPaymentChannels"
              :key="channel.code"
              :value="channel.code"
            >
              {{ channel.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('tenant.commerce.voucherNo')" required>
          <a-input
            v-model:value="payForm.voucherNo"
            allow-clear
            :maxlength="128"
            :placeholder="$t('tenant.commerce.voucherNoPlaceholder')"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.common.remark')">
          <a-textarea v-model:value="payForm.remark" :maxlength="500" :rows="3" show-count />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      centered
      v-model:open="invoiceOpen"
      :title="$t('tenant.commerce.applyInvoice')"
      @ok="handleInvoiceApply"
    >
      <a-form layout="vertical">
        <a-form-item :label="$t('tenant.commerce.invoiceTitle')" required>
          <a-input v-model:value="invoiceForm.title" />
        </a-form-item>
        <a-form-item :label="$t('tenant.commerce.taxNo')">
          <a-input v-model:value="invoiceForm.taxNo" />
        </a-form-item>
        <a-form-item :label="$t('tenant.common.remark')">
          <a-textarea v-model:value="invoiceForm.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      centered
      v-model:open="refundOpen"
      :title="$t('tenant.commerce.createRefund')"
      @ok="handleRefund"
    >
      <a-alert
        v-if="refundOffline"
        class="mb-4"
        :message="$t('tenant.commerce.offlineRefundHint')"
        show-icon
        type="info"
      />
      <a-form layout="vertical">
        <a-form-item :label="$t('tenant.commerce.refundAmountCents')" required>
          <a-input-number v-model:value="refundForm.amountCents" :min="1" style="width: 100%" />
        </a-form-item>
        <a-form-item :label="$t('tenant.commerce.refundReason')">
          <a-textarea v-model:value="refundForm.reason" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      centered
      v-model:open="invoiceStatusOpen"
      :title="$t('tenant.commerce.invoiceStatusTransition')"
      @ok="handleInvoiceStatus"
    >
      <a-form layout="vertical">
        <a-form-item :label="$t('tenant.commerce.targetStatus')">
          <a-tag :color="invoiceStatusMap[invoiceStatusForm.status]?.color">
            {{ invoiceStatusMap[invoiceStatusForm.status]?.text }}
          </a-tag>
        </a-form-item>
        <a-form-item
          v-if="invoiceStatusForm.status === 'issued'"
          :label="$t('tenant.commerce.invoiceNo')"
          required
        >
          <a-input v-model:value="invoiceStatusForm.invoiceNo" allow-clear />
        </a-form-item>
        <a-form-item
          v-if="invoiceStatusForm.status === 'issued'"
          :label="$t('tenant.commerce.attachmentId')"
        >
          <a-input
            v-model:value="invoiceStatusForm.attachmentId"
            allow-clear
            :placeholder="$t('tenant.commerce.attachmentIdPlaceholder')"
            style="width: 100%"
          />
        </a-form-item>
        <a-form-item
          v-if="invoiceStatusForm.status === 'issued'"
          :label="$t('tenant.commerce.electronicFileUrl')"
        >
          <a-input v-model:value="invoiceStatusForm.fileUrl" allow-clear />
        </a-form-item>
        <a-form-item :label="$t('tenant.common.remark')">
          <a-textarea v-model:value="invoiceStatusForm.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      centered
      v-model:open="contractOpen"
      :title="$t('tenant.commerce.contractSave')"
      @ok="handleContractSave"
    >
      <a-form layout="vertical">
        <a-form-item :label="$t('tenant.commerce.contractName')" required>
          <a-input v-model:value="contractForm.name" />
        </a-form-item>
        <a-form-item :label="$t('tenant.commerce.attachmentUrl')">
          <a-input v-model:value="contractForm.attachmentUrl" />
        </a-form-item>
        <a-form-item :label="$t('tenant.common.status')">
          <a-tag color="default">{{ $t('tenant.commerce.draft') }}</a-tag>
        </a-form-item>
        <a-form-item :label="$t('tenant.common.remark')">
          <a-textarea v-model:value="contractForm.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>
  </BusinessDataView>
</template>
