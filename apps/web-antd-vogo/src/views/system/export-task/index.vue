<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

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
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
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
  { dataIndex: 'createdAt', title: $t('operations.export.submittedAt'), width: 180 },
  { key: 'action', title: $t('operations.common.actions'), width: 260 },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getExportTaskListApi({
      ...search,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    rows.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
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

onMounted(loadData);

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
              {{ item }}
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
              {{ item }}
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
          <a-button :loading="loading" @click="loadData">
            {{ $t('operations.common.refresh') }}
          </a-button>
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
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="statusColor(record.status)">{{ record.status }}</a-tag>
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
                v-if="exportTaskActions(record.status).download"
                v-access:code="'system:export:download'"
                size="small"
                type="link"
                @click="download(record)"
              >
                {{ $t('operations.common.download') }}
              </a-button>
              <a-button
                v-if="exportTaskActions(record.status).cancel"
                v-access:code="'system:export:cancel'"
                size="small"
                type="link"
                @click="cancel(record)"
              >
                {{ $t('operations.common.cancel') }}
              </a-button>
              <a-button
                v-if="exportTaskActions(record.status).retry"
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
                {{ item }}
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
            v-for="key in [
              'id',
              'exportType',
              'status',
              'progress',
              'rowCount',
              'fileName',
              'fileSize',
              'error',
              'expiresAt',
              'startedAt',
              'finishedAt',
              'createdAt',
            ]"
            :key="key"
            :label="key"
          >
            {{ (detail as any)[key] || '-' }}
</a-descriptions-item><a-descriptions-item :label="$t('operations.export.queryJson')">
            <pre class="whitespace-pre-wrap">{{ JSON.stringify(detail.query, null, 2) }}</pre>
          </a-descriptions-item>
        </a-descriptions>
      </a-drawer>
    </div>
  </BusinessDataView>
</template>
