<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { SystemOperationsApi } from '#/api/system/operations';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { Modal } from 'ant-design-vue';

import {
  cancelQueueItemApi,
  getQueueListApi,
  getQueueOverviewApi,
  retryQueueItemsApi,
} from '#/api/system/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { labelValue } from '#/utils/list-text';

import { queueItemActions, queueStatusOptions } from '../operation-actions';

defineOptions({ name: 'QueueManagement' });

const { hasAccessByCodes } = useAccess();

const loading = ref(false);
const overview = ref<SystemOperationsApi.QueueOverviewItem[]>([]);
const rows = ref<SystemOperationsApi.QueueItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const search = reactive({
  keyword: '',
  queue: '',
  status: undefined as string | undefined,
});
const canRetry = computed(() => hasAccessByCodes(['system:queue:retry']));
const canCancel = computed(() => hasAccessByCodes(['system:queue:cancel']));
function retryable(row: SystemOperationsApi.QueueItem) {
  return row.queue === search.queue && queueItemActions(row.queue, row.status, row).retry;
}
function pending(row: SystemOperationsApi.QueueItem) {
  return (
    row.queue === search.queue &&
    row.status === (row.queue === 'attachment_delete' ? 'pending' : 'queued') &&
    queueItemActions(row.queue, row.status, row).cancel
  );
}
const { allSelected, clearSelection, selectedIds, rowSelection, loadingAction, handleBatchAction } =
  useTableBatchSelection<SystemOperationsApi.QueueItem>({
    onSuccess: loadData,
    getCheckboxProps: (row) => ({
      disabled: !(canRetry.value && retryable(row)) && !(canCancel.value && pending(row)),
    }),
  });
const batchActions = computed(() => [
  ...(canRetry.value
    ? [
        {
          key: 'retry',
          label: $t('operations.queue.batchRetry'),
          disabled: !allSelected(retryable),
          confirm: $t('operations.queue.batchRetryConfirm', { count: selectedIds.value.length }),
          run: () => handleBatchAction((ids) => retryQueueItemsApi(search.queue, ids)),
        },
      ]
    : []),
  ...(canCancel.value
    ? [
        {
          key: 'cancel',
          label: $t('operations.common.batchCancelPending'),
          danger: true,
          disabled: !allSelected(pending),
          run: () => handleBatchAction((ids) => cancelQueueItemApi(search.queue, ids, true)),
        },
      ]
    : []),
]);
const statusOptions = computed(() => queueStatusOptions(search.queue));

const SECONDS_PER_MINUTE = 60;
const SECONDS_PER_HOUR = 3600;
const SECONDS_PER_DAY = 86_400;
const columns = computed(() => [
  { fixed: 'left' as const, dataIndex: 'id', title: 'ID', width: LIST_WIDTH.id },
  { dataIndex: 'subject', title: $t('operations.queue.subject'), width: 260 },
  {
    dataIndex: 'retryCount',
    align: 'right' as const,
    title: $t('operations.common.retryCount'),
    width: 100,
  },
  { dataIndex: 'error', title: $t('operations.common.error'), width: 300 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 110 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('operations.common.createdAt'),
    width: LIST_WIDTH.dateTime,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'updatedAt',
    title: $t('operations.common.updatedAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(2),
]);

function queueName(queue: string) {
  return $t(`operations.queue.names.${queue}`);
}

function statusName(status: string) {
  return $t(`operations.queue.statuses.${status}`);
}

function backlogText(seconds: number) {
  if (seconds < SECONDS_PER_MINUTE) return $t('operations.queue.backlogSeconds', { n: seconds });
  if (seconds < SECONDS_PER_HOUR) {
    return $t('operations.queue.backlogMinutes', { n: Math.floor(seconds / SECONDS_PER_MINUTE) });
  }
  if (seconds < SECONDS_PER_DAY) {
    return $t('operations.queue.backlogHours', { n: Math.floor(seconds / SECONDS_PER_HOUR) });
  }
  return $t('operations.queue.backlogDays', { n: Math.floor(seconds / SECONDS_PER_DAY) });
}

// 切换队列时状态筛选失效，各队列的状态集合不同。
function selectQueue(queue: string) {
  search.queue = queue;
  search.status = undefined;
  search.keyword = '';
  handleSearch();
}

const {
  applied,
  beginRequest,
  refresh,
  search: handleSearch,
} = useListQuery({
  filters: () => ({ keyword: search.keyword, status: search.status }),
  load: loadData,
  pagination,
  clearSelection,
});

// 重置只清状态和关键字，仍看当前队列。
function handleReset() {
  search.status = undefined;
  search.keyword = '';
  handleSearch();
}

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const result = await getQueueOverviewApi();
    if (!isCurrent()) return;
    overview.value = result.items;
    // 首次打开或当前队列不在概览中时，选中第一个队列。
    if (!overview.value.some((item) => item.queue === search.queue)) {
      clearSelection();
      search.queue = overview.value[0]?.queue ?? '';
      search.status = undefined;
      applied.value = { ...applied.value, status: undefined };
    }
    if (!search.queue) {
      rows.value = [];
      pagination.total = 0;
      return;
    }
    const listData = await getQueueListApi({
      keyword: applied.value.keyword.trim() || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      queue: search.queue,
      status: applied.value.status,
    });
    if (!isCurrent()) return;
    rows.value = listData.items;
    pagination.total = listData.total;
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

function retry(record: SystemOperationsApi.QueueItem) {
  Modal.confirm({
    content: $t('operations.queue.retryConfirm', { subject: record.subject }),
    title: $t('operations.common.confirm'),
    onOk: async () => {
      await retryQueueItemsApi(record.queue, [record.id]);
      await refresh();
    },
  });
}

function cancel(record: SystemOperationsApi.QueueItem) {
  Modal.confirm({
    content: $t('operations.queue.cancelConfirm', { subject: record.subject }),
    okType: 'danger',
    title: $t('operations.common.confirm'),
    onOk: async () => {
      await cancelQueueItemApi(record.queue, [record.id]);
      await refresh();
    },
  });
}

onMounted(loadData);
</script>

<template>
  <BusinessDataView :title="$t('operations.queue.title')">
    <template #summary>
      <a-row v-access:code="'system:queue:list'" :gutter="[16, 16]">
        <a-col v-for="item in overview" :key="item.queue" :xs="24" :md="12" :xl="8">
          <a-card
            class="cursor-pointer"
            :title="queueName(item.queue)"
            size="small"
            @click="selectQueue(item.queue)"
          >
            <a-row :gutter="8">
              <a-col :sm="6" :xs="12">
                <a-statistic :title="$t('operations.queue.total')" :value="item.total" />
              </a-col>
              <a-col :sm="6" :xs="12">
                <a-statistic :title="$t('operations.queue.pending')" :value="item.pending" />
              </a-col>
              <a-col :sm="6" :xs="12">
                <a-statistic :title="$t('operations.queue.processing')" :value="item.processing" />
              </a-col>
              <a-col :sm="6" :xs="12">
                <a-statistic :title="$t('operations.queue.failed')" :value="item.failed" />
              </a-col>
            </a-row>
            <div v-if="item.oldestPendingSeconds > 0" class="mt-3 text-sm text-orange-600">
              {{
                labelValue(
                  $t('operations.queue.oldestBacklog'),
                  backlogText(item.oldestPendingSeconds),
                )
              }}
            </div>
            <a-alert
              v-if="item.latestError"
              class="mt-3"
              :message="item.latestError"
              type="error"
            />
          </a-card>
        </a-col>
      </a-row>
    </template>
    <template #search>
      <a-form v-access:code="'system:queue:list'" layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('operations.queue.queue')">
          <a-select
            :value="search.queue"
            style="width: 220px"
            @change="(queue: unknown) => selectQueue(String(queue))"
          >
            <a-select-option v-for="item in overview" :key="item.queue" :value="item.queue">
              {{ queueName(item.queue) }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('operations.common.status')">
          <a-select
            v-model:value="search.status"
            :placeholder="$t('system.texts.select')"
            allow-clear
            data-test="queue-status-filter"
            style="width: 140px"
          >
            <a-select-option v-for="item in statusOptions" :key="item" :value="item">
              {{ statusName(item) }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('operations.common.keyword')">
          <a-input
            v-model:value="search.keyword"
            allow-clear
            data-test="queue-keyword"
            :placeholder="$t('operations.queue.keywordPlaceholder')"
            style="width: 220px"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template v-if="batchActions.length" #batch>
      <TableBatchActions
        :selected-count="selectedIds.length"
        :actions="batchActions"
        :busy="loading"
        :loading-action="loadingAction"
        @clear="clearSelection"
      />
    </template>
    <div v-access:code="'system:queue:list'">
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="{ ...pagination, showSizeChanger: true }"
        :row-selection="batchActions.length ? rowSelection : undefined"
        row-key="id"
        @change="
          (page: TablePaginationConfig) => {
            pagination.current = page.current || 1;
            pagination.pageSize = page.pageSize || pagination.pageSize;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            {{ statusName(record.status) }}
          </template>
          <TableRowActions
            v-else-if="column.key === 'action'"
            :items="[
              {
                key: 'retry',
                label: $t('operations.common.retry'),
                access: 'system:queue:retry',
                visible: Boolean(queueItemActions(record.queue, record.status, record).retry),
                run: () => retry(record),
              },
              {
                key: 'cancel',
                label: $t('operations.common.cancel'),
                access: 'system:queue:cancel',
                visible: Boolean(queueItemActions(record.queue, record.status, record).cancel),
                run: () => cancel(record),
              },
            ]"
          />
        </template>
      </a-table>
    </div>
  </BusinessDataView>
</template>
