<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  applyCommerceInvoiceApi,
  closeCommerceOrderApi,
  type CommerceApi,
  createCommerceOrderApi,
  createCommerceRefundApi,
  getCommerceContractListApi,
  getCommerceInvoiceListApi,
  getCommerceOrderListApi,
  getCommercePaymentChannelListApi,
  getCommercePaymentListApi,
  getCommerceRefundListApi,
  getSubscriptionListApi,
  payCommerceOrderApi,
  reconcileCommercePaymentApi,
  saveCommerceContractApi,
  updateCommerceContractStatusApi,
  updateCommerceInvoiceStatusApi,
} from '#/api/platform/commerce';
import { signAttachmentUrlApi } from '#/api/system/attachment';
import { getTenantPackageListApi, type TenantPackageApi } from '#/api/tenant/package';
import { getTenantListApi, type TenantApi } from '#/api/tenant/tenant';
import BusinessDataView from '#/components/business-data-view.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { isWebUrl } from '#/utils/web-url';

defineOptions({ name: 'TenantCommerce' });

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
});

const subscriptions = ref<CommerceApi.Subscription[]>([]);
const orders = ref<CommerceApi.Order[]>([]);
const payments = ref<CommerceApi.Payment[]>([]);
const paymentChannels = ref<CommerceApi.PaymentChannel[]>([]);
const refunds = ref<CommerceApi.Refund[]>([]);
const reconcileOffset = ref(0);
const reconciling = ref(false);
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

const paymentProviderLabels = computed<Record<string, string>>(() => ({
  alipay: $t('tenant.commerce.providerNames.alipay'),
  generic_hmac: $t('tenant.commerce.providerNames.genericHmac'),
  offline: $t('tenant.commerce.providerNames.offline'),
  wechat_pay: $t('tenant.commerce.providerNames.wechatPay'),
}));

const orderColumns = computed(() => [
  { dataIndex: 'orderNo', title: $t('tenant.commerce.orderNo'), width: 190 },
  { dataIndex: 'orderType', title: $t('tenant.commerce.orderType'), width: 120 },
  { dataIndex: 'tenantName', title: $t('tenant.common.tenant'), width: 160 },
  { dataIndex: 'packageName', title: $t('tenant.common.package'), width: 120 },
  { dataIndex: 'amountCents', title: $t('tenant.commerce.amount'), width: 110 },
  { dataIndex: 'months', title: $t('tenant.common.month'), width: 80 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: 100 },
  { dataIndex: 'createdAt', title: $t('tenant.common.createdAt'), width: 180 },
  { fixed: 'right' as const, key: 'action', title: $t('tenant.common.actions'), width: 220 },
]);

const invoiceColumns = computed(() => [
  { dataIndex: 'tenantName', title: $t('tenant.common.tenant'), width: 150 },
  { dataIndex: 'orderNo', title: $t('tenant.commerce.orderNo'), width: 190 },
  { dataIndex: 'title', title: $t('tenant.commerce.invoiceTitle'), width: 180 },
  { dataIndex: 'invoiceNo', title: $t('tenant.commerce.invoiceNo'), width: 150 },
  { dataIndex: 'amountCents', title: $t('tenant.commerce.amount'), width: 110 },
  { dataIndex: 'fileUrl', title: $t('tenant.commerce.electronicFile'), width: 100 },
  { dataIndex: 'issuedAt', title: $t('tenant.commerce.invoiceIssuedAt'), width: 180 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: 100 },
  { fixed: 'right' as const, key: 'action', title: $t('tenant.common.actions'), width: 170 },
]);

const contractColumns = computed(() => [
  { dataIndex: 'tenantName', title: $t('tenant.common.tenant'), width: 150 },
  { dataIndex: 'orderNo', title: $t('tenant.commerce.orderNo'), width: 190 },
  { dataIndex: 'name', title: $t('tenant.commerce.contractName'), width: 220 },
  { dataIndex: 'attachmentUrl', title: $t('tenant.commerce.attachment'), width: 100 },
  { dataIndex: 'reviewedAt', title: $t('tenant.commerce.reviewedAt'), width: 180 },
  { dataIndex: 'archivedAt', title: $t('tenant.commerce.archivedAt'), width: 180 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: 100 },
  { fixed: 'right' as const, key: 'action', title: $t('tenant.common.actions'), width: 230 },
]);

const subscriptionColumns = computed(() => [
  { dataIndex: 'tenantName', title: $t('tenant.common.tenant'), width: 180 },
  { dataIndex: 'packageName', title: $t('tenant.common.package'), width: 150 },
  { dataIndex: 'expireAt', title: $t('tenant.list.expireAt'), width: 180 },
  { dataIndex: 'autoRenew', title: $t('tenant.commerce.autoRenew'), width: 100 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: 100 },
  { dataIndex: 'createdAt', title: $t('tenant.common.createdAt'), width: 180 },
]);

const paymentColumns = computed(() => [
  { dataIndex: 'orderNo', title: $t('tenant.commerce.orderNo'), width: 190 },
  { dataIndex: 'provider', title: $t('tenant.commerce.channel'), width: 120 },
  {
    dataIndex: 'providerTradeNo',
    title: $t('tenant.commerce.channelTransaction'),
    width: 220,
  },
  { dataIndex: 'amountCents', title: $t('tenant.commerce.amount'), width: 120 },
  { dataIndex: 'paidAt', title: $t('tenant.commerce.paidAt'), width: 180 },
  { dataIndex: 'confirmedByName', title: $t('tenant.commerce.confirmedBy'), width: 120 },
  { dataIndex: 'confirmedAt', title: $t('tenant.commerce.confirmedAt'), width: 180 },
  { dataIndex: 'remark', title: $t('tenant.common.remark'), width: 220 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: 100 },
]);

const refundColumns = computed(() => [
  { dataIndex: 'orderNo', title: $t('tenant.commerce.orderNo'), width: 190 },
  { dataIndex: 'amountCents', title: $t('tenant.commerce.refundAmount'), width: 120 },
  { dataIndex: 'reason', title: $t('tenant.commerce.reason'), width: 260 },
  { dataIndex: 'refundedAt', title: $t('tenant.commerce.refundedAt'), width: 180 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: 100 },
  { key: 'action', title: $t('tenant.common.actions'), width: 100 },
]);

function paymentProviderLabel(code: string): string {
  return paymentProviderLabels.value[code] || code;
}

function refundStatusHint(refund: CommerceApi.Refund): string {
  if (refund.lastErrorCode) return $t('tenant.commerce.refundQueryFailed');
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
    getTenantListApi({ page: 1, pageSize: 1000 }),
    getTenantPackageListApi({ page: 1, pageSize: 1000 }),
    getCommercePaymentChannelListApi(),
  ]);
  tenantOptions.value = tenantRes.items;
  packageOptions.value = packageRes.items;
  paymentChannels.value = channelRes.items;
}

async function loadData() {
  loading.value = true;
  try {
    const params = {
      orderNo: filters.orderNo || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: filters.status,
      tenantId: filters.tenantId,
    };
    switch (activeTab.value) {
      case 'invoices': {
        const res = await getCommerceInvoiceListApi(params);
        invoices.value = res.items;
        pagination.total = res.total;

        break;
      }
      case 'orders': {
        const res = await getCommerceOrderListApi(params);
        orders.value = res.items;
        pagination.total = res.total;

        break;
      }
      case 'payments': {
        const res = await getCommercePaymentListApi(params);
        payments.value = res.items;
        pagination.total = res.total;

        break;
      }
      case 'refunds': {
        const res = await getCommerceRefundListApi(params);
        refunds.value = res.items;
        pagination.total = res.total;

        break;
      }
      case 'subscriptions': {
        const res = await getSubscriptionListApi(params);
        subscriptions.value = res.items;
        pagination.total = res.total;

        break;
      }
      default: {
        const res = await getCommerceContractListApi(params);
        contracts.value = res.items;
        pagination.total = res.total;
      }
    }
  } finally {
    loading.value = false;
  }
}

function handleTabChange() {
  resetPagination();
  loadData();
}

function handleSearch() {
  resetPagination();
  loadData();
}

function handleReset() {
  filters.orderNo = '';
  filters.status = undefined;
  filters.tenantId = undefined;
  handleSearch();
}

async function handleCreateOrder() {
  await createCommerceOrderApi(orderForm);
  message.success($t('tenant.commerce.orderCreated'));
  orderOpen.value = false;
  await loadData();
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
  await loadData();
}

async function handleReconcile() {
  if (reconciling.value) return;
  reconciling.value = true;
  try {
    const res = await reconcileCommercePaymentApi({ limit: 20, offset: reconcileOffset.value });
    const params = {
      checked: res.checked,
      mismatch: res.mismatch,
      refundChecked: res.refundChecked,
      refundErrors: res.refundErrors,
    };
    await loadData();
    if (res.hasMore) {
      reconcileOffset.value = res.nextOffset;
      message.info($t('tenant.commerce.reconcileBatchComplete', params));
      return;
    }
    reconcileOffset.value = 0;
    message.success($t('tenant.commerce.reconcileComplete', params));
  } finally {
    reconciling.value = false;
  }
}

async function handleInvoiceApply() {
  await applyCommerceInvoiceApi(invoiceForm);
  message.success($t('tenant.commerce.invoiceApplySubmitted'));
  invoiceOpen.value = false;
  await loadData();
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
  await loadData();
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
  await loadData();
}

function updateContractStatus(contract: CommerceApi.Contract, status: string) {
  if (
    status === 'reviewing' &&
    !hasAttachmentId(contract.attachmentId) &&
    !contract.attachmentUrl
  ) {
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
      await loadData();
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
      await loadData();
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
    await loadData();
  } finally {
    paying.value = false;
  }
}

onMounted(async () => {
  await loadOptions();
  await loadData();
});

function handleDataViewChange() {
  pagination.current = 1;
  void loadData();
}

useFieldAccess('tenant:subscription');
</script>

<template>
  <BusinessDataView
    :title="$t('tenant.commerce.title')"
    resource="tenant:subscription"
    :resources="['tenant:subscription', 'tenant:order', 'tenant:contract', 'tenant:invoice']"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline">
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
        <a-form-item :label="$t('tenant.commerce.orderNo')" data-field="orderNo" data-field-query>
          <a-input
            v-model:value="filters.orderNo"
            allow-clear
            :placeholder="$t('tenant.commerce.orderNoPlaceholder')"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.common.status')" data-field="status" data-field-query>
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
          <a-button type="primary" @click="handleSearch">
            {{ $t('tenant.common.query') }}
          </a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('tenant.common.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <div>
        <a-button
          v-access:code="'tenant:commerce:pay'"
          class="mr-2"
          :loading="reconciling"
          @click="handleReconcile"
        >
          {{ $t('tenant.commerce.reconcile') }}
        </a-button>
        <a-button v-access:code="'tenant:commerce:order'" type="primary" @click="orderOpen = true">
          {{ $t('tenant.commerce.createOrder') }}
        </a-button>
      </div>
    </template>
    <div class="px-5 pb-5">
      <a-card>
        <a-tabs v-model:active-key="activeTab" @change="handleTabChange">
          <a-tab-pane key="orders" :tab="$t('tenant.commerce.orders')">
            <a-table
              :columns="orderColumns"
              data-field-resource="tenant:order"
              :data-source="orders"
              :loading="loading"
              :pagination="{
                current: pagination.current,
                pageSize: pagination.pageSize,
                total: pagination.total,
                showSizeChanger: true,
              }"
              :scroll="{ x: 1200 }"
              row-key="id"
              @change="
                (p: any) => {
                  pagination.current = p.current || 1;
                  pagination.pageSize = p.pageSize || 10;
                  loadData();
                }
              "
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
                <template v-if="column.key === 'action'">
                  <a-button
                    v-access:code="'tenant:commerce:pay'"
                    v-if="record.status === 1"
                    size="small"
                    type="link"
                    @click="openPay(record)"
                  >
                    {{ $t('tenant.commerce.confirmPayment') }}
                  </a-button>
                  <a-button
                    v-access:code="'tenant:commerce:order'"
                    v-if="record.status === 1"
                    danger
                    size="small"
                    type="link"
                    @click="handleCloseOrder(record)"
                  >
                    {{ $t('tenant.commerce.closeOrder') }}
                  </a-button>
                  <a-button
                    v-access:code="'tenant:commerce:invoice'"
                    v-if="record.status === 2"
                    size="small"
                    type="link"
                    @click="openInvoice(record)"
                  >
                    {{ $t('tenant.commerce.applyInvoice') }}
                  </a-button>
                  <a-button
                    v-access:code="'tenant:commerce:contract'"
                    size="small"
                    type="link"
                    @click="openContract(record)"
                  >
                    {{ $t('tenant.commerce.contract') }}
                  </a-button>
                  <a-button
                    v-access:code="'tenant:commerce:pay'"
                    v-if="record.status === 2"
                    size="small"
                    type="link"
                    @click="openRefund(record)"
                  >
                    {{ $t('tenant.commerce.refunds') }}
                  </a-button>
                </template>
              </template>
            </a-table>
          </a-tab-pane>
          <a-tab-pane key="subscriptions" :tab="$t('tenant.commerce.subscriptions')">
            <a-table
              :scroll="{ x: 'max-content' }"
              :columns="subscriptionColumns"
              data-field-resource="tenant:subscription"
              :data-source="subscriptions"
              :loading="loading"
              :pagination="false"
              row-key="id"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.dataIndex === 'status'">
                  <a-tag color="green">{{ record.status }}</a-tag>
                </template>
                <template v-if="column.dataIndex === 'autoRenew'">
                  {{ record.autoRenew ? $t('tenant.commerce.yes') : $t('tenant.commerce.no') }}
                </template>
              </template>
            </a-table>
          </a-tab-pane>
          <a-tab-pane key="payments" :tab="$t('tenant.commerce.payments')">
            <a-table
              :scroll="{ x: 'max-content' }"
              :columns="paymentColumns"
              data-field-resource="tenant:payment"
              :data-source="payments"
              :loading="loading"
              :pagination="false"
              row-key="id"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.dataIndex === 'amountCents'">
                  {{ money(record.amountCents) }}
                </template>
                <template v-if="column.dataIndex === 'provider'">
                  {{ paymentProviderLabel(record.provider) }}
                </template>
                <template
                  v-if="
                    ['confirmedAt', 'confirmedByName', 'remark'].includes(
                      column.dataIndex as string,
                    )
                  "
                >
                  {{ record[column.dataIndex as string] || '-' }}
                </template>
              </template>
            </a-table>
          </a-tab-pane>
          <a-tab-pane key="refunds" :tab="$t('tenant.commerce.refunds')">
            <a-table
              :scroll="{ x: 'max-content' }"
              :columns="refundColumns"
              data-field-resource="tenant:refund"
              :data-source="refunds"
              :loading="loading"
              :pagination="false"
              row-key="id"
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
                <template v-if="column.key === 'action'">
                  <a-button
                    v-access:code="'tenant:commerce:pay'"
                    v-if="record.status === 'pending'"
                    size="small"
                    type="link"
                    @click="retryRefund(record)"
                  >
                    {{ $t('tenant.commerce.retryRefund') }}
                  </a-button>
                </template>
              </template>
            </a-table>
          </a-tab-pane>
          <a-tab-pane key="invoices" :tab="$t('tenant.commerce.fileInvoice')">
            <a-table
              :columns="invoiceColumns"
              data-field-resource="tenant:invoice"
              :data-source="invoices"
              :loading="loading"
              :pagination="false"
              :scroll="{ x: 1200 }"
              row-key="id"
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
                <template v-if="column.key === 'action'">
                  <a-button
                    v-access:code="'tenant:commerce:invoice'"
                    v-if="record.status === 'applied'"
                    size="small"
                    type="link"
                    @click="openInvoiceStatus(record, 'issued')"
                  >
                    {{ $t('tenant.commerce.issue') }}
                  </a-button>
                  <a-button
                    v-access:code="'tenant:commerce:invoice'"
                    v-if="record.status === 'applied'"
                    size="small"
                    type="link"
                    @click="openInvoiceStatus(record, 'rejected')"
                  >
                    {{ $t('tenant.commerce.reject') }}
                  </a-button>
                  <a-button
                    v-access:code="'tenant:commerce:invoice'"
                    v-if="record.status === 'issued'"
                    size="small"
                    type="link"
                    @click="openInvoiceStatus(record, 'voided')"
                  >
                    {{ $t('tenant.commerce.void') }}
                  </a-button>
                </template>
              </template>
            </a-table>
          </a-tab-pane>
          <a-tab-pane key="contracts" :tab="$t('tenant.commerce.contracts')">
            <a-table
              :columns="contractColumns"
              data-field-resource="tenant:contract"
              :data-source="contracts"
              :loading="loading"
              :pagination="false"
              :scroll="{ x: 1200 }"
              row-key="id"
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
                <template v-if="column.key === 'action'">
                  <a-button
                    v-access:code="'tenant:commerce:contract'"
                    v-if="record.status === 'draft' || record.status === 'rejected'"
                    size="small"
                    type="link"
                    @click="updateContractStatus(record, 'reviewing')"
                  >
                    {{ $t('tenant.commerce.review') }}
                  </a-button>
                  <a-button
                    v-access:code="'tenant:commerce:contract'"
                    v-if="record.status === 'reviewing'"
                    size="small"
                    type="link"
                    @click="updateContractStatus(record, 'approved')"
                  >
                    {{ $t('tenant.commerce.approve') }}
                  </a-button>
                  <a-button
                    v-access:code="'tenant:commerce:contract'"
                    v-if="record.status === 'reviewing'"
                    size="small"
                    type="link"
                    @click="updateContractStatus(record, 'rejected')"
                  >
                    {{ $t('tenant.commerce.reject') }}
                  </a-button>
                  <a-button
                    v-access:code="'tenant:commerce:contract'"
                    v-if="record.status === 'approved'"
                    size="small"
                    type="link"
                    @click="updateContractStatus(record, 'signed')"
                  >
                    {{ $t('tenant.commerce.markSigned') }}
                  </a-button>
                  <a-button
                    v-access:code="'tenant:commerce:contract'"
                    v-if="record.status === 'approved' || record.status === 'signed'"
                    size="small"
                    type="link"
                    @click="updateContractStatus(record, 'archived')"
                  >
                    {{ $t('tenant.commerce.archive') }}
                  </a-button>
                </template>
              </template>
            </a-table>
          </a-tab-pane>
        </a-tabs>
      </a-card>

      <a-modal
        v-model:open="orderOpen"
        :title="$t('tenant.commerce.createOrder')"
        @ok="handleCreateOrder"
      >
        <a-form :label-col="{ span: 6 }">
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
            <a-input-number
              v-model:value="orderForm.unitAmountCents"
              :min="0"
              style="width: 100%"
            />
          </a-form-item>
          <a-form-item :label="$t('tenant.commerce.orderSubject')">
            <a-input v-model:value="orderForm.subject" allow-clear />
          </a-form-item>
        </a-form>
      </a-modal>

      <a-modal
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
        <a-form :label-col="{ span: 6 }">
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
        v-model:open="invoiceOpen"
        :title="$t('tenant.commerce.applyInvoice')"
        @ok="handleInvoiceApply"
      >
        <a-form :label-col="{ span: 6 }">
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
        <a-form :label-col="{ span: 6 }">
          <a-form-item :label="$t('tenant.commerce.refundAmountCents')" required>
            <a-input-number v-model:value="refundForm.amountCents" :min="1" style="width: 100%" />
          </a-form-item>
          <a-form-item :label="$t('tenant.commerce.refundReason')">
            <a-textarea v-model:value="refundForm.reason" :rows="3" />
          </a-form-item>
        </a-form>
      </a-modal>

      <a-modal
        v-model:open="invoiceStatusOpen"
        :title="$t('tenant.commerce.invoiceStatusTransition')"
        @ok="handleInvoiceStatus"
      >
        <a-form :label-col="{ span: 6 }">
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
        v-model:open="contractOpen"
        :title="$t('tenant.commerce.contractSave')"
        @ok="handleContractSave"
      >
        <a-form :label-col="{ span: 6 }">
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
    </div>
  </BusinessDataView>
</template>
