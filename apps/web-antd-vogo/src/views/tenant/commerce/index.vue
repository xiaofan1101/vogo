<script lang="ts" setup>
import type { RefundTarget } from './commerce-options';

import type { CommerceApi } from '#/api/platform/commerce';
import type { TenantPackageApi } from '#/api/tenant/package';
import type { TenantApi } from '#/api/tenant/tenant';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  closeCommerceOrderApi,
  getCommerceContractListApi,
  getCommerceInvoiceListApi,
  getCommerceOrderListApi,
  getCommercePaymentChannelListApi,
  getCommercePaymentListApi,
  getCommerceRefundListApi,
  updateCommerceContractStatusApi,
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
import { isWebUrl } from '#/utils/web-url';

import {
  hasAttachmentId,
  money,
  OFFLINE_PROVIDER,
  refundStatusColor,
  refundStatusHint,
  useCommerceStatusMaps,
} from './commerce-options';
import ContractDialog from './components/contract-dialog.vue';
import InvoiceApplyDialog from './components/invoice-apply-dialog.vue';
import InvoiceStatusDialog from './components/invoice-status-dialog.vue';
import OrderCreateDialog from './components/order-create-dialog.vue';
import PayDialog from './components/pay-dialog.vue';
import RefundDialog from './components/refund-dialog.vue';
import { hasContractAttachment, useCommerceBatch } from './use-commerce-batch';
import { useCommerceColumns } from './use-commerce-columns';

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

const orderCreateOpen = ref(false);
const activeOrder = ref<CommerceApi.Order>();
const payOpen = ref(false);
const invoiceApplyOpen = ref(false);
const contractOpen = ref(false);
const refundOpen = ref(false);
const refundTarget = ref<RefundTarget>();
const invoiceStatusOpen = ref(false);
const invoiceStatusRecord = ref<CommerceApi.Invoice>();
const invoiceStatusTarget = ref('');

const { contractStatusMap, invoiceStatusMap, orderStatusMap, orderTypeMap } =
  useCommerceStatusMaps();
const { contractColumns, invoiceColumns, orderColumns, paymentColumns, refundColumns } =
  useCommerceColumns();

const manualPaymentChannels = computed(() =>
  paymentChannels.value.filter((channel) => channel.manualConfirm),
);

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

function openOrderDialog(open: 'contract' | 'invoice', order: CommerceApi.Order) {
  activeOrder.value = order;
  if (open === 'contract') contractOpen.value = true;
  else invoiceApplyOpen.value = true;
}

function openRefund(order: CommerceApi.Order) {
  refundTarget.value = {
    amountCents: order.amountCents,
    offline: order.payMethod === OFFLINE_PROVIDER,
    orderId: order.id,
    reason: '',
    tenantId: order.tenantId,
  };
  refundOpen.value = true;
}

// 重试沿用原退款记录的请求号，服务端按它认出是同一笔退款。
function retryRefund(refund: CommerceApi.Refund) {
  refundTarget.value = {
    amountCents: refund.amountCents,
    offline: refund.provider === OFFLINE_PROVIDER,
    orderId: refund.orderId,
    reason: refund.reason,
    requestId: refund.id,
    tenantId: refund.tenantId,
  };
  refundOpen.value = true;
}

function openInvoiceStatus(invoice: CommerceApi.Invoice, status: string) {
  invoiceStatusRecord.value = invoice;
  invoiceStatusTarget.value = status;
  invoiceStatusOpen.value = true;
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
  if (manualPaymentChannels.value.length === 0) {
    message.warning($t('tenant.commerce.noManualChannel'));
    return;
  }
  activeOrder.value = order;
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
      <ListCreateButton v-access:code="'tenant:commerce:order'" @click="orderCreateOpen = true">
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
                  run: () => openOrderDialog('invoice', record),
                },
                {
                  key: 'openContract',
                  label: $t('tenant.commerce.contract'),
                  access: 'tenant:commerce:contract',
                  run: () => openOrderDialog('contract', record),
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

    <OrderCreateDialog
      v-model:open="orderCreateOpen"
      :package-options="packageOptions"
      :tenant-options="tenantOptions"
      @success="refresh"
    />
    <PayDialog
      v-model:open="payOpen"
      :channels="manualPaymentChannels"
      :record="activeOrder"
      @success="refresh"
    />
    <InvoiceApplyDialog v-model:open="invoiceApplyOpen" :record="activeOrder" @success="refresh" />
    <RefundDialog v-model:open="refundOpen" :target="refundTarget" @success="refresh" />
    <InvoiceStatusDialog
      v-model:open="invoiceStatusOpen"
      :record="invoiceStatusRecord"
      :status="invoiceStatusTarget"
      @success="refresh"
    />
    <ContractDialog v-model:open="contractOpen" :record="activeOrder" @success="refresh" />
  </BusinessDataView>
</template>
