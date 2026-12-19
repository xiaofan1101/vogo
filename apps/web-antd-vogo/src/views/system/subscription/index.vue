<script lang="ts" setup>
import type { SubscriptionApi } from '#/api/system/subscription';

import { computed, onMounted, reactive, ref } from 'vue';

import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  cancelSubscriptionOrderApi,
  getSubscriptionOrderListApi,
  getSubscriptionOverviewApi,
  renewSubscriptionApi,
} from '#/api/system/subscription';
import BusinessDataView from '#/components/business-data-view.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { labelText, labelValue } from '#/utils/list-text';

defineOptions({ name: 'MySubscription' });

const ORDER_STATUS_PENDING = 1;
const ORDER_STATUS_PAID = 2;
const DEFAULT_RENEW_MONTHS = 12;

const overviewLoading = ref(false);
const overview = ref<SubscriptionApi.Overview>();
const ordersLoading = ref(false);
const orders = ref<SubscriptionApi.Order[]>([]);
const exportSelection = useTableExportSelection(() => orders.value.map((row) => row.id));
const orderStatus = ref(0);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });

const renewOpen = ref(false);
const renewMonths = ref(DEFAULT_RENEW_MONTHS);
const renewing = ref(false);
const cancelling = ref(false);

const lifecycleColors: Record<SubscriptionApi.Lifecycle, string> = {
  active: 'green',
  disabled: 'red',
  expired: 'red',
  expiring: 'orange',
  grace: 'gold',
};

const orderStatusMap = computed<Record<number, { color: string; text: string }>>(() => ({
  1: { color: 'orange', text: $t('system.subscription.orderStatusPending') },
  2: { color: 'green', text: $t('system.subscription.orderStatusPaid') },
  3: { color: 'default', text: $t('system.subscription.orderStatusClosed') },
}));

const orderTypeMap = computed<Record<string, { color: string; text: string }>>(() => ({
  platform: { color: 'default', text: $t('system.subscription.orderTypePlatform') },
  renewal: { color: 'blue', text: $t('system.subscription.orderTypeRenewal') },
}));

const quotaLabels = computed<Record<string, string>>(() => ({
  max_storage: $t('system.subscription.quotaStorage'),
  max_users: $t('system.subscription.quotaUsers'),
  rate_limit_scale: $t('system.subscription.quotaRateLimitScale'),
}));

const orderColumns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'orderNo',
    title: $t('system.subscription.orderNo'),
    width: LIST_WIDTH.orderNo,
  },
  { dataIndex: 'orderType', title: $t('system.subscription.orderType'), width: 110 },
  {
    dataIndex: 'amountCents',
    align: 'right' as const,
    title: $t('system.subscription.orderAmount'),
    width: 120,
  },
  {
    align: 'right' as const,
    dataIndex: 'months',
    title: $t('system.subscription.duration'),
    width: 100,
  },
  { dataIndex: 'paidAt', title: $t('system.subscription.paidAt'), width: LIST_WIDTH.dateTime },
  { dataIndex: 'status', title: $t('system.subscription.orderStatus'), width: LIST_WIDTH.status },
  {
    dataIndex: 'createdAt',
    title: $t('system.subscription.createdAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(1, 110),
]);

const selectedOption = computed(() =>
  overview.value?.renewalOptions.find((option) => option.months === renewMonths.value),
);

const canRequestRenewal = computed(
  () => Boolean(overview.value?.renewalOptions.length) && !overview.value?.pendingRenewal,
);

function money(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

function formatTime(value: string): string {
  return formatDateTime(value) || '-';
}

function quotaValue(quota: SubscriptionApi.Quota): string {
  if (quota.key === 'rate_limit_scale') {
    return $t('system.subscription.scaleValue', { scale: quota.limit });
  }
  const limit = quota.limit > 0 ? quota.limit : $t('system.subscription.unlimited');
  return `${quota.currentUsage} / ${limit}`;
}

function quotaColor(quota: SubscriptionApi.Quota): string {
  if (quota.percent >= 100) return '#ff4d4f';
  if (quota.percent >= 80) return '#faad14';
  return '#52c41a';
}

async function loadOverview() {
  overviewLoading.value = true;
  try {
    overview.value = await getSubscriptionOverviewApi();
  } finally {
    overviewLoading.value = false;
  }
}

async function loadOrders() {
  ordersLoading.value = true;
  const sortRequest = sorting.start();
  try {
    const result = await getSubscriptionOrderListApi({
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.orderStatus,
    });
    if (!sortRequest.accept()) return;
    orders.value = result.items;
    pagination.total = result.total;
  } finally {
    if (sortRequest.finish()) ordersLoading.value = false;
  }
}

async function reload() {
  exportSelection.clearSelection();
  await Promise.all([loadOverview(), loadOrders()]);
}

const {
  sorting,
  applied,
  refresh,
  search: handleSearch,
} = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => ({ orderStatus: orderStatus.value }),
  load: loadOrders,
  pagination,
});

function handleReset() {
  sorting.reset();
  orderStatus.value = 0;
  handleSearch();
}

function handleTableChange(page: { current?: number; pageSize?: number }) {
  pagination.current = page.current || 1;
  pagination.pageSize = page.pageSize || 10;
  loadOrders();
}

function openRenew() {
  const options = overview.value?.renewalOptions ?? [];
  const preferred = options.find((option) => option.months === DEFAULT_RENEW_MONTHS);
  renewMonths.value = preferred?.months ?? options[0]?.months ?? DEFAULT_RENEW_MONTHS;
  renewOpen.value = true;
}

async function submitRenew() {
  renewing.value = true;
  try {
    const result = await renewSubscriptionApi(renewMonths.value);
    message.success($t('system.subscription.renewSubmitted', { orderNo: result.orderNo }));
    renewOpen.value = false;
    pagination.current = 1;
    await reload();
  } finally {
    renewing.value = false;
  }
}

function confirmCancel(orderId: string, orderNo: string) {
  Modal.confirm({
    content: $t('system.subscription.cancelRenewalConfirm', { orderNo }),
    okType: 'danger',
    title: $t('system.subscription.cancelRenewal'),
    onOk: async () => {
      cancelling.value = true;
      try {
        const result = await cancelSubscriptionOrderApi(orderId);
        message.success(
          result.status === ORDER_STATUS_PAID
            ? $t('system.subscription.cancelPaid')
            : $t('system.subscription.cancelled'),
        );
        await reload();
      } finally {
        cancelling.value = false;
      }
    },
  });
}

onMounted(reload);
</script>

<template>
  <BusinessDataView
    :export-selection="exportSelection"
    v-access:code="'system:subscription:view'"
    :description="$t('system.subscription.description')"
    :title="$t('system.subscription.title')"
  >
    <template #extra>
      <a-button
        v-access:code="'system:subscription:renew'"
        :disabled="!canRequestRenewal"
        :title="overview?.pendingRenewal ? $t('system.subscription.pendingRenewalBlock') : ''"
        type="primary"
        @click="openRenew"
      >
        {{ $t('system.subscription.renew') }}
      </a-button>
    </template>
    <template #summary>
      <a-spin :spinning="overviewLoading">
        <div v-if="overview" class="flex flex-col gap-4">
          <a-alert
            v-if="overview.readOnly"
            :message="$t('system.subscription.readOnlyHint')"
            show-icon
            type="warning"
          />
          <a-alert v-if="overview.pendingRenewal" show-icon type="info">
            <template #message>{{ $t('system.subscription.pendingRenewal') }}</template>
            <template #description>
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span>
                  {{
                    $t('system.subscription.pendingRenewalHint', {
                      amount: money(overview.pendingRenewal.amountCents),
                      months: overview.pendingRenewal.months,
                      orderNo: overview.pendingRenewal.orderNo,
                    })
                  }}
                </span>
                <a-button
                  v-access:code="'system:subscription:cancel'"
                  danger
                  :loading="cancelling"
                  size="small"
                  @click="
                    confirmCancel(overview.pendingRenewal.id, overview.pendingRenewal.orderNo)
                  "
                >
                  {{ $t('system.subscription.cancelRenewal') }}
                </a-button>
              </div>
            </template>
          </a-alert>

          <a-row :gutter="[16, 16]">
            <a-col :lg="8" :span="24">
              <a-card class="h-full" size="small">
                <div class="text-xs text-gray-400">{{ $t('system.subscription.package') }}</div>
                <div
                  class="mt-1 line-clamp-2 text-lg font-medium break-words"
                  :title="overview.packageName"
                >
                  {{ overview.packageName || $t('system.subscription.noPackage') }}
                </div>
                <div class="mt-2 text-xs text-gray-400">
                  {{ $t('system.subscription.modules') }}
                </div>
                <div class="mt-1 flex flex-wrap gap-1">
                  <a-tag v-for="module in overview.modules" :key="module.name">
                    {{ module.title }}
                  </a-tag>
                  <span v-if="!overview.modules.length" class="text-xs text-gray-400">
                    {{ $t('system.subscription.noModules') }}
                  </span>
                </div>
                <div v-if="!overview.renewalOptions.length" class="mt-2 text-xs text-orange-500">
                  {{ $t('system.subscription.noRenewalOptions') }}
                </div>
              </a-card>
            </a-col>
            <a-col :lg="8" :span="24">
              <a-card class="h-full" size="small">
                <div class="text-xs text-gray-400">{{ $t('system.subscription.status') }}</div>
                <a-tag class="mt-1" :color="lifecycleColors[overview.lifecycle]">
                  {{ $t(`system.subscription.lifecycle.${overview.lifecycle}`) }}
                </a-tag>
                <div v-if="overview.graceEndsAt" class="mt-2 text-xs text-gray-500">
                  {{
                    labelValue(
                      $t('system.subscription.graceEndsAt'),
                      formatTime(overview.graceEndsAt),
                    )
                  }}
                </div>
              </a-card>
            </a-col>
            <a-col :lg="8" :span="24">
              <a-card class="h-full" size="small">
                <div class="text-xs text-gray-400">{{ $t('system.subscription.expireAt') }}</div>
                <div class="mt-1 text-lg font-medium">
                  {{
                    overview.expireAt
                      ? formatTime(overview.expireAt)
                      : $t('system.subscription.permanent')
                  }}
                </div>
                <div v-if="overview.remainingDays !== null" class="mt-1 text-xs">
                  {{ labelText($t('system.subscription.remainingDays')) }}
                  <span :class="overview.remainingDays <= 7 ? 'text-orange-500' : 'text-green-600'">
                    {{ $t('system.subscription.daysValue', { days: overview.remainingDays }) }}
                  </span>
                </div>
              </a-card>
            </a-col>
          </a-row>

          <a-card size="small" :title="$t('system.subscription.quotas')">
            <a-row :gutter="16">
              <a-col v-for="quota in overview.quotas" :key="quota.key" :lg="8" :span="24">
                <div class="text-xs text-gray-400">{{ quotaLabels[quota.key] || quota.key }}</div>
                <div class="mt-1 font-medium">{{ quotaValue(quota) }}</div>
                <a-progress
                  v-if="quota.key !== 'rate_limit_scale' && quota.limit > 0"
                  :percent="quota.percent"
                  size="small"
                  :stroke-color="quotaColor(quota)"
                />
              </a-col>
            </a-row>
          </a-card>

          <a-card size="small" :title="$t('system.subscription.offlinePayment')">
            <div v-if="overview.offlinePaymentInstruction" class="whitespace-pre-wrap text-sm">
              {{ overview.offlinePaymentInstruction }}
            </div>
            <div v-else class="text-sm text-gray-400">
              {{ $t('system.subscription.offlinePaymentEmpty') }}
            </div>
          </a-card>
        </div>
      </a-spin>
    </template>
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('system.subscription.orderStatus')">
          <a-select v-model:value="orderStatus" :style="{ width: '140px' }">
            <a-select-option :value="0">{{ $t('system.subscription.allStatus') }}</a-select-option>
            <a-select-option :value="1">
              {{ $t('system.subscription.orderStatusPending') }}
            </a-select-option>
            <a-select-option :value="2">
              {{ $t('system.subscription.orderStatusPaid') }}
            </a-select-option>
            <a-select-option :value="3">
              {{ $t('system.subscription.orderStatusClosed') }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="ordersLoading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="subscription"
      :row-selection="exportSelection.rowSelection"
      :columns="orderColumns"
      :data-source="orders"
      :loading="ordersLoading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showSizeChanger: true,
      }"
      :scroll="{ x: 'max-content' }"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'orderType'">
          <a-tag :color="orderTypeMap[record.orderType as string]?.color">
            {{ orderTypeMap[record.orderType as string]?.text ?? record.orderType }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'amountCents'">
          {{ money(record.amountCents) }}
        </template>
        <template v-else-if="column.dataIndex === 'months'">
          {{ $t('system.subscription.monthsValue', { months: record.months }) }}
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <a-tag :color="orderStatusMap[record.status as number]?.color">
            {{ orderStatusMap[record.status as number]?.text }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'createdAt' || column.dataIndex === 'paidAt'">
          {{ formatTime(record[column.dataIndex as string]) }}
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'confirmCancel',
              label: $t('system.subscription.cancelRenewal'),
              access: 'system:subscription:cancel',
              visible: Boolean(
                record.orderType === 'renewal' && record.status === ORDER_STATUS_PENDING,
              ),
              danger: true,
              run: () => confirmCancel(record.id, record.orderNo),
            },
          ]"
        />
      </template>
    </a-table>

    <a-modal
      centered
      v-model:open="renewOpen"
      :confirm-loading="renewing"
      :title="$t('system.subscription.renewTitle')"
      @ok="submitRenew"
    >
      <p class="mb-4 text-sm text-gray-500">{{ $t('system.subscription.renewHint') }}</p>
      <a-form layout="vertical">
        <a-form-item :label="$t('system.subscription.duration')">
          <a-radio-group v-model:value="renewMonths" button-style="solid">
            <a-radio-button
              v-for="option in overview?.renewalOptions ?? []"
              :key="option.months"
              :value="option.months"
            >
              {{ $t('system.subscription.monthsValue', { months: option.months }) }}
            </a-radio-button>
          </a-radio-group>
        </a-form-item>
        <a-form-item :label="$t('system.subscription.amount')">
          <span class="text-lg font-medium">
            {{
              selectedOption && selectedOption.amountCents > 0
                ? money(selectedOption.amountCents)
                : $t('system.subscription.freeAmount')
            }}
          </span>
        </a-form-item>
        <a-form-item :label="$t('system.subscription.offlinePayment')">
          <div v-if="overview?.offlinePaymentInstruction" class="whitespace-pre-wrap text-sm">
            {{ overview.offlinePaymentInstruction }}
          </div>
          <div v-else class="text-sm text-gray-400">
            {{ $t('system.subscription.offlinePaymentEmpty') }}
          </div>
        </a-form-item>
      </a-form>
    </a-modal>
  </BusinessDataView>
</template>
