<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type {
  DeliveryRecord,
  DeliveryStatus,
  NotificationChannel,
} from '#/api/notification-center';

import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  getNotificationDeliveriesApi,
  notificationChannels,
  retryNotificationDeliveryApi,
} from '#/api/notification-center';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { setFilterDateRange } from '#/utils/list-filters';
defineOptions({ name: 'NotificationDeliveries' });
const { listExport, setListExport } = useListExport();
const t = (key: string) => $t(`notification-center.${key}`);
const { hasAccessByCodes } = useAccess();
const items = ref<DeliveryRecord[]>([]);
const loading = ref(false);
const filters = reactive<{
  channel?: NotificationChannel;
  keyword: string;
  noticeId?: string;
  status?: DeliveryStatus;
}>({ keyword: '' });
const range = ref<[string, string]>();
const listTotal = useListTotal();
const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showSizeChanger: true,
  showTotal: listTotal.text,
});
const statuses: DeliveryStatus[] = ['queued', 'sending', 'sent', 'failed', 'unknown', 'cancelled'];
const columns = computed(() => [
  { fixed: 'left' as const, title: t('subject'), dataIndex: 'title', key: 'title', width: 240 },
  { title: t('recipient'), dataIndex: 'userName', key: 'userName', width: 200 },
  { title: t('address'), dataIndex: 'receiverMasked', key: 'receiverMasked', width: 180 },
  { title: t('channel'), dataIndex: 'channel', key: 'channel', width: 110 },
  {
    customRender: renderDateTimeCell,
    title: t('sentAt'),
    dataIndex: 'sentAt',
    key: 'sentAt',
    width: LIST_WIDTH.dateTime,
  },
  {
    align: 'right' as const,
    title: t('attempts'),
    dataIndex: 'attempts',
    key: 'attempts',
    width: 100,
  },
  { title: t('error'), dataIndex: 'error', key: 'error', width: 240 },
  { title: t('status'), key: 'status', width: 120 },
  {
    customRender: renderDateTimeCell,
    title: t('createdAt'),
    dataIndex: 'createdAt',
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(1),
]);
const canBatch = computed(() => hasAccessByCodes(['notification:delivery:retry']));
const {
  clearSelection: clearBatchSelection,
  loadingAction: batchLoading,
  selectedIds: batchIds,
  rowSelection: batchSelection,
  handleBatchAction,
} = useTableBatchSelection<DeliveryRecord>({
  onSuccess: () => load(),
  getCheckboxProps: (row) => ({ disabled: row.status !== 'failed' }),
});
async function load() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    // 服务端按 RFC 3339 解析时间，上限不含。
    const times: { createdFrom?: string; createdTo?: string } = {};
    setFilterDateRange(times, 'createdFrom', 'createdTo', applied.value.range);
    const listParams = {
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      ...applied.value.filters,
      ...times,
    };
    const data = await getNotificationDeliveriesApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('delivery', listParams, data);

    items.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getNotificationDeliveriesApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}
const { sorting, applied, refresh, search } = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => ({ filters, range: range.value }),
  load,
  pagination,
});
function reset() {
  sorting.reset();
  filters.keyword = '';
  filters.channel = undefined;
  filters.status = undefined;
  filters.noticeId = undefined;
  range.value = undefined;
  search();
}
function retry(record: DeliveryRecord) {
  Modal.confirm({
    title: t('retryTitle'),
    content: t('retryHint'),
    async onOk() {
      await retryNotificationDeliveryApi([record.id]);
      message.success(t('queuedAgain'));
      await refresh();
    },
  });
}
// 从公告列表点数字进来时只看这条公告的投递，可带投递状态。
const route = useRoute();
function readNoticeFromRoute() {
  const { noticeId, status } = route.query;
  if (typeof noticeId !== 'string' || !noticeId) return false;
  filters.noticeId = noticeId;
  filters.status = statuses.find((value) => value === status);
  return true;
}
const noticeTitle = computed(() => items.value[0]?.title ?? applied.value.filters.noticeId);
function clearNotice() {
  filters.noticeId = undefined;
  search();
}
onMounted(() => {
  if (readNoticeFromRoute()) search();
  else load();
});
// 页面缓存着时再从公告列表进来，按新的公告重新查；离开这一页时路由也会变，不处理。
watch(
  () => route.fullPath,
  () => {
    if (route.path === '/notification-center/deliveries/notifications' && readNoticeFromRoute())
      search();
  },
);
</script>
<template>
  <BusinessDataView :list-export="listExport" :title="t('deliveryTitle')">
    <template v-if="canBatch" #batch
      ><TableBatchActions
        :busy="loading"
        :selected-count="batchIds.length"
        :loading-action="batchLoading"
        @clear="clearBatchSelection"
        :actions="[
          {
            key: 'retry',
            label: $t('operations.common.retry'),
            run: () => handleBatchAction(retryNotificationDeliveryApi),
          },
        ]"
    /></template>
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="t('keyword')">
          <a-input
            v-model:value="filters.keyword"
            allow-clear
            :placeholder="t('searchDeliveries')"
          />
        </a-form-item>
        <a-form-item :label="t('channel')">
          <a-select
            v-model:value="filters.channel"
            allow-clear
            :placeholder="t('channel')"
            :style="{ width: '130px' }"
            :options="
              notificationChannels
                .filter((channel) => channel !== 'inbox')
                .map((value) => ({ value, label: t(value) }))
            "
          />
        </a-form-item>
        <a-form-item :label="t('status')">
          <a-select
            v-model:value="filters.status"
            allow-clear
            :placeholder="t('status')"
            :style="{ width: '140px' }"
            :options="statuses.map((value) => ({ value, label: t(value) }))"
          />
        </a-form-item>
        <a-form-item :label="t('createdAt')">
          <HistoryRangePicker v-model:value="range" />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-alert class="mb-4" type="info" show-icon :message="t('deliveryHint')" />
    <div v-if="applied.filters.noticeId" class="mb-4">
      <a-tag closable data-test="notice-filter" @close.prevent="clearNotice">
        {{ $t('notification-center.onlyNotice', { title: noticeTitle }) }}
      </a-tag>
    </div>
    <a-table
      :sorting="sorting"
      sort-resource="delivery"
      :row-selection="canBatch ? batchSelection : undefined"
      size="middle"
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="pagination"
      :scroll="{ x: 1590 }"
      row-key="id"
      @change="
        (page: TablePaginationConfig) => {
          pagination.current = page.current ?? 1;
          pagination.pageSize = page.pageSize ?? pagination.pageSize;
          load();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'channel'">{{ t(record.channel) }}</template>
        <template v-else-if="column.key === 'status'">
          <a-tag
            :color="
              record.status === 'sent'
                ? 'green'
                : record.status === 'failed'
                  ? 'red'
                  : record.status === 'unknown'
                    ? 'orange'
                    : 'default'
            "
          >
            {{ t(record.status) }}
          </a-tag>
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'retry',
              label: t('retry'),
              visible: Boolean(hasAccessByCodes(['notification:delivery:retry'])),
              disabled: record.status !== 'failed',
              run: () => retry(record),
            },
          ]"
        />
      </template>
    </a-table>
  </BusinessDataView>
</template>
