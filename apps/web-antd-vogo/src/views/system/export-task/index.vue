<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';
import { downloadFileFromBlob } from '@vben/utils';

import { message } from 'ant-design-vue';

import {
  cancelExportTaskApi,
  createExportTaskApi,
  downloadExportTaskApi,
  getExportTaskDetailApi,
  getExportTaskListApi,
  retryExportTaskApi,
  type SystemOperationsApi,
} from '#/api/system/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';

import { exportTaskActions } from '../operation-actions';

defineOptions({ name: 'SystemExportTask' });

const loading = ref(false);
const creating = ref(false);
const createOpen = ref(false);
const detailOpen = ref(false);
const rows = ref<SystemOperationsApi.ExportTaskItem[]>([]);
const detail = ref<SystemOperationsApi.ExportTaskItem>();
const PAGE_SIZE = 20;
// 有排队或运行中的任务时定时刷新进度，全部结束后停止。
const REFRESH_INTERVAL_MS = 3000;
const ACTIVE_STATUSES = new Set(['queued', 'running']);
const DETAIL_FIELDS = [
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

const { hasAccessByCodes } = useAccess();
const userStore = useUserStore();
const canAudit = computed(() => hasAccessByCodes(['system:export:audit']));
const scope = ref<'all' | 'mine'>('mine');
let refreshTimer: ReturnType<typeof setInterval> | undefined;
let isUnmounted = false;

const pagination = reactive({
  current: 1,
  pageSize: PAGE_SIZE,
  showSizeChanger: true,
  total: 0,
});
const search = reactive({
  exportType: undefined as string | undefined,
  status: undefined as string | undefined,
});
const createForm = reactive({ exportType: 'member', queryText: '{}' });
const exportTypes = ['user', 'member', 'oper_log', 'login_log'];
const columns = computed(() => [
  { dataIndex: 'id', title: 'ID', width: 170 },
  { dataIndex: 'exportType', title: $t('operations.export.type'), width: 140 },
  { dataIndex: 'progress', title: $t('operations.export.progress'), width: 180 },
  { dataIndex: 'rowCount', title: $t('operations.export.rowCount'), width: 110 },
  { dataIndex: 'fileName', title: $t('operations.export.fileName'), width: 260 },
  { dataIndex: 'expiresAt', title: $t('operations.export.expiresAt'), width: 180 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 110 },
  ...(scope.value === 'all'
    ? [{ dataIndex: 'createdByName', title: $t('operations.export.submittedBy'), width: 140 }]
    : []),
  { dataIndex: 'createdAt', title: $t('operations.export.submittedAt'), width: 180 },
  { key: 'action', title: $t('operations.common.actions'), width: 260 },
]);

function typeLabel(type: string) {
  return $t(`operations.export.types.${type}`);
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

async function loadData(silent = false) {
  if (!silent) loading.value = true;
  let isLoaded = false;
  try {
    const data = await getExportTaskListApi({
      ...search,
      all: scope.value === 'all' || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    rows.value = data.items;
    pagination.total = data.total;
    isLoaded = true;
  } finally {
    loading.value = false;
    // 离开页面或加载失败后停止轮询，避免后台持续请求或每隔几秒重复报错；手动刷新可恢复。
    if (isLoaded && !isUnmounted) {
      updateRefresh();
    } else {
      stopRefresh();
    }
  }
}

function handleScopeChange() {
  pagination.current = 1;
  void loadData();
}

async function createTask() {
  let query: Record<string, any>;
  try {
    query = JSON.parse(createForm.queryText || '{}');
  } catch {
    message.warning($t('operations.export.invalidQuery'));
    return;
  }
  creating.value = true;
  try {
    await createExportTaskApi(createForm.exportType, query);
    message.success($t('operations.export.created'));
    createOpen.value = false;
    await loadData();
  } finally {
    creating.value = false;
  }
}

async function showDetail(record: SystemOperationsApi.ExportTaskItem) {
  detail.value = (await getExportTaskDetailApi(record.id)).item;
  detailOpen.value = true;
}

async function cancel(record: SystemOperationsApi.ExportTaskItem) {
  await cancelExportTaskApi(record.id);
  await loadData();
}
async function retry(record: SystemOperationsApi.ExportTaskItem) {
  await retryExportTaskApi(record.id);
  await loadData();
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
  pagination.current = 1;
  void loadData();
}

useFieldAccess('system:export-task');
</script>

<template>
  <BusinessDataView
    :title="$t('operations.export.title')"
    resource="system:export-task"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <div v-access:code="'system:export:list'" class="flex flex-wrap items-center gap-2">
        <a-space wrap>
          <a-select
            v-model:value="search.exportType"
            :placeholder="$t('operations.export.type')"
            allow-clear
            style="width: 150px"
          >
            <a-select-option v-for="item in exportTypes" :key="item" :value="item">
              {{ typeLabel(item) }}
            </a-select-option>
          </a-select>
          <a-select
            v-model:value="search.status"
            :placeholder="$t('operations.common.status')"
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
          <a-button
            @click="
              pagination.current = 1;
              loadData();
            "
          >
            {{ $t('operations.common.search') }}
          </a-button>
          <a-button :loading="loading" @click="loadData()">
            {{ $t('operations.common.refresh') }}
          </a-button>
          <a-radio-group
            v-if="canAudit"
            v-model:value="scope"
            button-style="solid"
            @change="handleScopeChange"
          >
            <a-radio-button value="mine">{{ $t('operations.export.scopeMine') }}</a-radio-button>
            <a-radio-button data-test="export-scope-all" value="all">
              {{ $t('operations.export.scopeAll') }}
            </a-radio-button>
          </a-radio-group>
        </a-space>
      </div>
    </template>
    <template #actions>
      <div v-access:code="'system:export:list'" class="flex flex-wrap items-center gap-2">
        <a-button v-access:code="'system:export:create'" type="primary" @click="createOpen = true">
          {{ $t('operations.export.create') }}
        </a-button>
      </div>
    </template>
    <div v-access:code="'system:export:list'" class="px-5 pb-5">
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        scroll-x="1400"
        @change="
          (page: any) => {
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
          <template v-else-if="column.key === 'action'">
            <a-space wrap>
              <a-button size="small" type="link" @click="showDetail(record)">
                {{ $t('operations.common.detail') }}
              </a-button>
              <a-button
                v-if="isOwn(record) && exportTaskActions(record.status).download"
                v-access:code="'system:export:download'"
                size="small"
                type="link"
                @click="download(record)"
              >
                {{ $t('operations.common.download') }}
              </a-button>
              <a-button
                v-if="isOwn(record) && exportTaskActions(record.status).cancel"
                v-access:code="'system:export:cancel'"
                size="small"
                type="link"
                @click="cancel(record)"
              >
                {{ $t('operations.common.cancel') }}
              </a-button>
              <a-button
                v-if="isOwn(record) && exportTaskActions(record.status).retry"
                v-access:code="'system:export:retry'"
                size="small"
                type="link"
                @click="retry(record)"
              >
                {{ $t('operations.common.retry') }}
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>

      <a-modal
        v-model:open="createOpen"
        :confirm-loading="creating"
        :title="$t('operations.export.create')"
        @ok="createTask"
      >
        <a-form layout="vertical">
          <a-form-item :label="$t('operations.export.type')">
            <a-select v-model:value="createForm.exportType">
              <a-select-option v-for="item in exportTypes" :key="item" :value="item">
                {{ typeLabel(item) }}
              </a-select-option>
            </a-select>
</a-form-item><a-form-item :label="$t('operations.export.queryJson')">
            <a-textarea v-model:value="createForm.queryText" :rows="8" />
          </a-form-item>
        </a-form>
      </a-modal>
      <a-drawer v-model:open="detailOpen" :title="$t('operations.export.detail')" :width="680">
        <a-descriptions v-if="detail" bordered :column="1" size="small">
          <a-descriptions-item
            v-for="key in DETAIL_FIELDS"
            :key="key"
            :label="$t(`operations.export.fields.${key}`)"
          >
            <template v-if="key === 'exportType'">{{ typeLabel(detail.exportType) }}</template>
            <template v-else-if="key === 'status'">{{ statusLabel(detail.status) }}</template>
            <template v-else>{{ (detail as any)[key] || '-' }}</template>
</a-descriptions-item><a-descriptions-item :label="$t('operations.export.queryJson')">
            <pre class="whitespace-pre-wrap">{{ JSON.stringify(detail.query, null, 2) }}</pre>
          </a-descriptions-item>
        </a-descriptions>
      </a-drawer>
    </div>
  </BusinessDataView>
</template>
