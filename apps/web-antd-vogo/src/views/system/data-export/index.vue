<script lang="ts" setup>
import type { DataExportApi } from '#/api/system/data-export';

import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';

import { formatDateTime } from '@vben/utils';

import { message } from 'ant-design-vue';

import {
  createDataExportApi,
  downloadDataExportApi,
  getDataExportListApi,
} from '#/api/system/data-export';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListRefreshButton from '#/components/list-refresh-button.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListSorting } from '#/composables/use-list-sorting';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { saveStoredFileDownload } from '#/utils/stored-file-download';

defineOptions({ name: 'TenantDataExport' });

const PAGE_SIZE = 10;
// 后端每页最多 50 条。
const PAGE_SIZE_OPTIONS = ['10', '20', '50'];
// 有排队或导出中的记录时定时刷新，全部结束后停止。
const REFRESH_INTERVAL_MS = 3000;
const ACTIVE_STATUSES = new Set<DataExportApi.Status>(['queued', 'running']);
const BYTES_PER_KB = 1024;
const BYTES_PER_MB = BYTES_PER_KB * 1024;
const BYTES_PER_GB = BYTES_PER_MB * 1024;

const loading = ref(false);
const rows = ref<DataExportApi.Item[]>([]);
const retentionDays = ref(0);
const createOpen = ref(false);
const creating = ref(false);
const pagination = reactive({
  current: 1,
  pageSize: PAGE_SIZE,
  pageSizeOptions: PAGE_SIZE_OPTIONS,
  showSizeChanger: true,
  total: 0,
});
let refreshTimer: ReturnType<typeof setInterval> | undefined;
let isUnmounted = false;
// 轮询和翻页的请求可能交错返回，只采用最后一次发出的请求结果。
let latestRequest = 0;

const columns = computed(() => [
  { dataIndex: 'size', align: 'right' as const, title: $t('system.dataExport.size'), width: 120 },
  { dataIndex: 'expiresAt', title: $t('system.dataExport.expiresAt'), width: LIST_WIDTH.dateTime },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 110 },
  {
    dataIndex: 'createdByName',
    title: $t('system.dataExport.submittedBy'),
    width: LIST_WIDTH.actor,
  },
  {
    dataIndex: 'createdAt',
    title: $t('system.dataExport.submittedAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(1),
]);

const statusColors: Record<DataExportApi.Status, string> = {
  expired: 'default',
  failed: 'red',
  queued: 'blue',
  running: 'orange',
  success: 'green',
};

// 后端同样限制每个租户只有一个进行中的导出，这里提前禁用按钮并说明原因。按接口返回的整个租户的情况判断，
// 进行中的导出不在当前页时也一样（翻页后按钮不会变成可点，刷新也不会停）。
const hasUnfinishedExport = ref(false);
const hasActiveExport = computed(
  () => hasUnfinishedExport.value || rows.value.some((row) => ACTIVE_STATUSES.has(row.status)),
);

function statusLabel(status: DataExportApi.Status): string {
  return $t(`system.dataExport.statuses.${status}`);
}

function formatSize(size: number): string {
  if (size >= BYTES_PER_GB) return `${(size / BYTES_PER_GB).toFixed(2)} GB`;
  if (size >= BYTES_PER_MB) return `${(size / BYTES_PER_MB).toFixed(2)} MB`;
  if (size >= BYTES_PER_KB) return `${(size / BYTES_PER_KB).toFixed(2)} KB`;
  return `${size} B`;
}

function formatTime(value: string): string {
  return formatDateTime(value) || '-';
}

function stopRefresh() {
  clearInterval(refreshTimer);
  refreshTimer = undefined;
}

function updateRefresh() {
  if (hasActiveExport.value && !refreshTimer) {
    // 后台刷新失败时请求层已提示错误，这里只停止轮询。
    refreshTimer = setInterval(() => loadData(true).catch(stopRefresh), REFRESH_INTERVAL_MS);
  } else if (!hasActiveExport.value) {
    stopRefresh();
  }
}

const sorting = useListSorting(loadData, pagination);
async function loadData(silent = false) {
  const request = ++latestRequest;
  if (!silent) loading.value = true;
  let isLoaded = false;
  const sortRequest = sorting.start();
  try {
    const data = await getDataExportListApi({
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    if (request !== latestRequest) return;
    rows.value = data.items;
    pagination.total = data.total;
    retentionDays.value = data.retentionDays;
    hasUnfinishedExport.value = data.hasUnfinished;
    sortRequest.accept();
    isLoaded = true;
  } finally {
    if (sortRequest.finish() && request === latestRequest) {
      loading.value = false;
      // 离开页面或加载失败后停止轮询，避免后台持续请求或反复报错；手动刷新可恢复。
      if (isLoaded && !isUnmounted) {
        updateRefresh();
      } else {
        stopRefresh();
      }
    }
  }
}

function handleTableChange(page: { current?: number; pageSize?: number }) {
  pagination.current = page.current || 1;
  pagination.pageSize = page.pageSize || PAGE_SIZE;
  void loadData();
}

function handleCreate() {
  createOpen.value = true;
}

async function submitCreate() {
  creating.value = true;
  try {
    await createDataExportApi();
    createOpen.value = false;
    message.success($t('system.dataExport.created'));
    pagination.current = 1;
    await loadData();
  } finally {
    creating.value = false;
  }
}

async function download(record: DataExportApi.Item) {
  const blob = await downloadDataExportApi(record.id);
  await saveStoredFileDownload(blob, `data-export-${record.id}.zip`);
}

onMounted(() => loadData());
onBeforeUnmount(() => {
  isUnmounted = true;
  stopRefresh();
});
</script>

<template>
  <BusinessDataView
    v-access:code="'system:data-export:list'"
    :description="$t('system.dataExport.description')"
    :title="$t('system.dataExport.title')"
  >
    <template #extra>
      <ListRefreshButton :loading="loading" @click="loadData()" />
      <ListCreateButton
        v-access:code="'system:data-export:create'"
        data-test="data-export-create"
        :disabled="hasActiveExport"
        :title="hasActiveExport ? $t('system.dataExport.activeHint') : ''"
        @click="handleCreate"
      >
        {{ $t('system.dataExport.create') }}
      </ListCreateButton>
    </template>

    <a-alert class="mb-4" show-icon type="info">
      <template #message>{{ $t('system.dataExport.noticeTitle') }}</template>
      <template #description>
        <ul class="list-disc space-y-1 ps-5" data-test="data-export-notice">
          <li>{{ $t('system.dataExport.includes') }}</li>
          <li>{{ $t('system.dataExport.stripped') }}</li>
          <li>{{ $t('system.dataExport.notBackup') }}</li>
          <li v-if="retentionDays > 0">
            {{ $t('system.dataExport.retention', { days: retentionDays }) }}
          </li>
          <li>{{ $t('system.dataExport.limit') }}</li>
          <li>{{ $t('system.dataExport.fieldAccess') }}</li>
        </ul>
      </template>
    </a-alert>

    <a-table
      :sorting="sorting"
      sort-resource="dataExport"
      :columns="columns"
      :data-source="rows"
      :loading="loading"
      :pagination="pagination"
      :scroll="{ x: 'max-content' }"
      row-key="id"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'status'">
          <a-tooltip :title="record.status === 'failed' ? record.error : ''">
            <a-tag :color="statusColors[record.status as DataExportApi.Status]">
              {{ statusLabel(record.status) }}
            </a-tag>
          </a-tooltip>
        </template>
        <template v-else-if="column.dataIndex === 'size'">
          {{ record.status === 'success' ? formatSize(record.size) : '-' }}
        </template>
        <template v-else-if="column.dataIndex === 'expiresAt'">
          {{ formatTime(record.expiresAt) }}
        </template>
        <template v-else-if="column.dataIndex === 'createdAt'">
          {{ formatTime(record.createdAt) }}
        </template>
        <template v-else-if="column.dataIndex === 'createdByName'">
          {{ record.createdByName || '-' }}
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'download',
              label: $t('system.texts.download'),
              access: 'system:data-export:download',
              visible: Boolean(record.downloadable),
              testId: 'data-export-download',
              run: () => download(record),
            },
          ]"
        />
      </template>
    </a-table>

    <a-modal
      v-model:open="createOpen"
      :confirm-loading="creating"
      :title="$t('system.dataExport.confirmTitle')"
      @ok="submitCreate"
    >
      <p>{{ $t('system.dataExport.confirmContent') }}</p>
    </a-modal>
  </BusinessDataView>
</template>
