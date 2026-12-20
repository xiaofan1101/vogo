<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { SystemOperationsApi } from '#/api/system/operations';

import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';
import { downloadFileFromBlob, formatDateTime } from '@vben/utils';

import {
  cancelExportTaskApi,
  downloadExportTaskApi,
  getExportTaskDetailApi,
  getExportTaskListApi,
  retryExportTaskApi,
} from '#/api/system/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { exportPermissions, exportTitleKey } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { exportTaskActions } from '../operation-actions';

defineOptions({ name: 'ExportTaskManagement' });

const loading = ref(false);
const detailOpen = ref(false);
const rows = ref<SystemOperationsApi.ExportTaskItem[]>([]);
const detail = ref<SystemOperationsApi.ExportTaskItem>();
const PAGE_SIZE = 20;
// 有排队或运行中的任务时定时刷新进度，全部结束后停止。
const REFRESH_INTERVAL_MS = 3000;
const ACTIVE_STATUSES = new Set(['queued', 'running']);
const DETAIL_FIELDS: (keyof SystemOperationsApi.ExportTaskItem)[] = [
  'id',
  'exportType',
  'status',
  'createdByName',
  'progress',
  'rowCount',
  'fileName',
  'fileSize',
  'error',
  'expiresAt',
  'startedAt',
  'finishedAt',
  'createdAt',
];
const DETAIL_TIME_FIELDS = new Set<keyof SystemOperationsApi.ExportTaskItem>([
  'createdAt',
  'expiresAt',
  'finishedAt',
  'startedAt',
]);

const { hasAccessByCodes } = useAccess();
const userStore = useUserStore();
const canAudit = computed(() => hasAccessByCodes(['system:export:audit']));
const scope = ref<'all' | 'mine'>('mine');
let refreshTimer: ReturnType<typeof setInterval> | undefined;
let isUnmounted = false;

const listTotal = useListTotal();
const pagination = reactive({
  current: 1,
  pageSize: PAGE_SIZE,
  showSizeChanger: true,
  showTotal: listTotal.text,
  total: 0,
});
const search = reactive({
  exportType: undefined as string | undefined,
  status: undefined as string | undefined,
});
const exportTypes = Object.keys(exportPermissions);
const columns = computed(() => [
  { fixed: 'left' as const, dataIndex: 'id', title: 'ID', width: LIST_WIDTH.id },
  { dataIndex: 'exportType', title: $t('operations.export.type'), width: 180 },
  { dataIndex: 'progress', title: $t('operations.export.progress'), width: 180 },
  {
    dataIndex: 'rowCount',
    align: 'right' as const,
    title: $t('operations.export.rowCount'),
    width: 110,
  },
  { dataIndex: 'fileName', title: $t('operations.export.fileName'), width: 260 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'expiresAt',
    title: $t('operations.export.expiresAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 110 },
  ...(scope.value === 'all'
    ? [
        {
          dataIndex: 'createdByName',
          title: $t('operations.export.submittedBy'),
          width: LIST_WIDTH.actor,
        },
      ]
    : []),
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('operations.export.submittedAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn('more'),
]);

function typeLabel(type: string) {
  return $t(exportTitleKey(type));
}

function statusLabel(status: string) {
  return $t(`operations.export.statuses.${status}`);
}

// 下载、取消、重试只对自己提交的任务开放；审计视图只能查看。
function isOwn(record: SystemOperationsApi.ExportTaskItem) {
  return String(record.createdBy) === String(userStore.userInfo?.userId ?? '');
}

function stopRefresh() {
  clearInterval(refreshTimer);
  refreshTimer = undefined;
}

function updateRefresh() {
  const active = rows.value.some((row) => ACTIVE_STATUSES.has(row.status));
  if (active && !refreshTimer) {
    // 后台刷新失败时请求层已提示错误，这里只停止轮询。
    refreshTimer = setInterval(() => loadData(true).catch(stopRefresh), REFRESH_INTERVAL_MS);
  } else if (!active) {
    stopRefresh();
  }
}

// 轮询和切换视图、翻页的请求可能交错返回，只采用最后一次发出的请求结果。
let latestRequest = 0;

const canRetryBatch = computed(() => hasAccessByCodes(['system:export:retry']));
const canCancelBatch = computed(() => hasAccessByCodes(['system:export:cancel']));
const canBatch = computed(() => canRetryBatch.value || canCancelBatch.value);
const taskActions = computed(() => [
  ...(canCancelBatch.value
    ? [
        {
          key: 'cancel',
          label: $t('operations.common.cancel'),
          disabled: batchRows.value.some((r) => r.status !== 'queued'),
          run: () => handleBatchAction((ids) => cancelExportTaskApi(ids, true)),
        },
      ]
    : []),
  ...(canRetryBatch.value
    ? [
        {
          key: 'retry',
          label: $t('operations.common.retry'),
          disabled: batchRows.value.some((r) => r.status !== 'failed'),
          run: () => handleBatchAction(retryExportTaskApi),
        },
      ]
    : []),
]);
const {
  clearSelection: clearBatchSelection,
  loadingAction: batchLoading,
  selectedIds: batchIds,
  rowSelection: batchSelection,
  handleBatchAction,
  selectedRows: batchRows,
} = useTableBatchSelection<SystemOperationsApi.ExportTaskItem>({
  onSuccess: () => loadData(),
  getCheckboxProps: (row) => ({
    disabled:
      !isOwn(row) ||
      !(
        (row.status === 'failed' && canRetryBatch.value) ||
        (row.status === 'queued' && canCancelBatch.value)
      ),
  }),
});
async function loadData(silent = false) {
  if (silent && batchIds.value.length > 0) return;
  const request = ++latestRequest;
  if (!silent) loading.value = true;
  let isLoaded = false;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...applied.value,
      all: scope.value === 'all' || undefined,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getExportTaskListApi(listParams);
    if (request !== latestRequest || (silent && batchIds.value.length > 0)) return;
    rows.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getExportTaskListApi({ ...listParams, exactTotal: true }, options),
    );
    sortRequest.accept();
    isLoaded = true;
  } finally {
    if (sortRequest.finish() && request === latestRequest) {
      loading.value = false;
      // 离开页面或加载失败后停止轮询，避免后台持续请求或每隔几秒重复报错；手动刷新可恢复。
      if (isLoaded && !isUnmounted) {
        updateRefresh();
      } else {
        stopRefresh();
      }
    }
  }
}

function handleScopeChange() {
  pagination.current = 1;
  void refresh();
}

const {
  sorting,
  applied,
  refresh,
  search: handleSearch,
} = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => search,
  load: loadData,
  pagination,
});

function handleReset() {
  sorting.reset();
  search.exportType = undefined;
  search.status = undefined;
  handleSearch();
}

async function showDetail(record: SystemOperationsApi.ExportTaskItem) {
  const result = await getExportTaskDetailApi(record.id);
  detail.value = result.item;
  detailOpen.value = true;
}

async function cancel(record: SystemOperationsApi.ExportTaskItem) {
  await cancelExportTaskApi([record.id]);
  await refresh();
}
async function retry(record: SystemOperationsApi.ExportTaskItem) {
  await retryExportTaskApi([record.id]);
  await refresh();
}
async function download(record: SystemOperationsApi.ExportTaskItem) {
  const blob = await downloadExportTaskApi(record.id);
  downloadFileFromBlob({ fileName: record.fileName || `${record.exportType}.csv`, source: blob });
}

function statusColor(status: string) {
  if (status === 'succeeded') return 'green';
  if (status === 'failed') return 'red';
  if (status === 'cancelled') return 'default';
  return 'blue';
}

onMounted(() => loadData());
onBeforeUnmount(() => {
  isUnmounted = true;
  stopRefresh();
});

function handleDataViewChange() {
  sorting.reset(true);
  pagination.current = 1;
  void refresh();
}

useFieldAccess('system:export-task');
</script>

<template>
  <BusinessDataView :title="$t('operations.export.title')" @change="handleDataViewChange">
    <template v-if="canBatch" #batch
      ><TableBatchActions
        :busy="loading"
        :selected-count="batchIds.length"
        :loading-action="batchLoading"
        @clear="clearBatchSelection"
        :actions="taskActions"
    /></template>
    <template #search>
      <a-form v-access:code="'system:export:list'" layout="inline" @submit.prevent="handleSearch">
        <a-form-item v-if="canAudit" :label="$t('operations.export.scope')">
          <a-radio-group v-model:value="scope" button-style="solid" @change="handleScopeChange">
            <a-radio-button value="mine">{{ $t('operations.export.scopeMine') }}</a-radio-button>
            <a-radio-button data-test="export-scope-all" value="all">
              {{ $t('operations.export.scopeAll') }}
            </a-radio-button>
          </a-radio-group>
        </a-form-item>
        <a-form-item :label="$t('operations.export.type')">
          <a-select
            v-model:value="search.exportType"
            :placeholder="$t('system.texts.select')"
            allow-clear
            style="width: 150px"
          >
            <a-select-option v-for="item in exportTypes" :key="item" :value="item">
              {{ typeLabel(item) }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('operations.common.status')">
          <a-select
            v-model:value="search.status"
            :placeholder="$t('system.texts.select')"
            allow-clear
            style="width: 140px"
          >
            <a-select-option
              v-for="item in ['queued', 'running', 'succeeded', 'failed', 'cancelled', 'expired']"
              :key="item"
              :value="item"
            >
              {{ statusLabel(item) }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <div v-access:code="'system:export:list'">
      <a-table
        :sorting="sorting"
        sort-resource="exportTask"
        :row-selection="canBatch ? batchSelection : undefined"
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        scroll-x="1400"
        @change="
          (page: TablePaginationConfig) => {
            pagination.current = page.current || 1;
            pagination.pageSize = page.pageSize || PAGE_SIZE;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'exportType'">
            {{ typeLabel(record.exportType) }}
          </template>
          <template v-else-if="column.dataIndex === 'progress'">
            <a-progress :percent="record.progress" size="small" />
          </template>
          <TableRowActions
            v-else-if="column.key === 'action'"
            :items="[
              {
                key: 'showDetail',
                label: $t('operations.common.detail'),
                run: () => showDetail(record),
              },
              {
                key: 'download',
                label: $t('operations.common.download'),
                access: 'system:export:download',
                visible: Boolean(isOwn(record) && exportTaskActions(record.status).download),
                run: () => download(record),
              },
              {
                key: 'cancel',
                label: $t('operations.common.cancel'),
                access: 'system:export:cancel',
                visible: Boolean(isOwn(record) && exportTaskActions(record.status).cancel),
                run: () => cancel(record),
              },
              {
                key: 'retry',
                label: $t('operations.common.retry'),
                access: 'system:export:retry',
                visible: Boolean(isOwn(record) && exportTaskActions(record.status).retry),
                run: () => retry(record),
              },
            ]"
          />
        </template>
      </a-table>

      <a-drawer v-model:open="detailOpen" :title="$t('operations.export.detail')" :width="680">
        <a-descriptions v-if="detail" bordered :column="1" size="small">
          <a-descriptions-item
            v-for="key in DETAIL_FIELDS"
            :key="key"
            :label="$t(`operations.export.fields.${key}`)"
          >
            <template v-if="key === 'exportType'">{{ typeLabel(detail.exportType) }}</template>
            <template v-else-if="key === 'status'">{{ statusLabel(detail.status) }}</template>
            <template v-else-if="DETAIL_TIME_FIELDS.has(key)">
              {{ formatDateTime(String(detail[key] ?? '')) || '-' }}
            </template>
            <template v-else>{{ detail[key] || '-' }}</template>
          </a-descriptions-item>
          <a-descriptions-item :label="$t('operations.export.queryJson')">
            <pre class="whitespace-pre-wrap">{{ JSON.stringify(detail.query, null, 2) }}</pre>
          </a-descriptions-item>
        </a-descriptions>
      </a-drawer>
    </div>
  </BusinessDataView>
</template>
