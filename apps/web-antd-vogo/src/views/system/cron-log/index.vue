<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  clearSystemCronLogApi,
  getSystemCronLogApi,
  getSystemCronLogDetailApi,
  retrySystemCronLogApi,
  type SystemStatusApi,
} from '#/api/system/status';
import { $t } from '#/locales';

defineOptions({ name: 'SystemCronLog' });

const loading = ref(false);
const dataSource = ref<SystemStatusApi.CronLogItem[]>([]);
const selectedRowKeys = ref<string[]>([]);
const detailOpen = ref(false);
const detail = ref<SystemStatusApi.CronLogItem>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ taskName: '', status: undefined as number | undefined });

const columns = computed(() => [
  { dataIndex: 'taskName', title: $t('system.texts.taskName') },
  { dataIndex: 'invokeTarget', title: $t('system.texts.invocationTarget'), width: 180 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 90 },
  { dataIndex: 'error', title: $t('system.texts.errorMessage'), ellipsis: true },
  { dataIndex: 'duration', title: $t('system.texts.durationMs'), width: 110 },
  { dataIndex: 'startedAt', title: $t('system.texts.startTime'), width: 180 },
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 140 },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getSystemCronLogApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      taskName: searchForm.taskName || undefined,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
    selectedRowKeys.value = [];
  } finally {
    loading.value = false;
  }
}

function handleTableChange(page: any) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

async function showDetail(record: SystemStatusApi.CronLogItem) {
  detail.value = (await getSystemCronLogDetailApi(record.id)).item;
  detailOpen.value = true;
}

function retry(record: SystemStatusApi.CronLogItem) {
  Modal.confirm({
    title: $t('system.texts.retryTask'),
    content: $t('system.texts.retryArg0', { arg0: record.taskName }),
    async onOk() {
      await retrySystemCronLogApi(record.id);
      message.success($t('system.texts.taskRetryCompleted'));
      await loadData();
    },
  });
}

function clearLogs() {
  const ids = selectedRowKeys.value;
  Modal.confirm({
    title: $t('system.texts.cleanUpScheduledTaskLogs'),
    content:
      ids.length > 0
        ? $t('system.texts.deleteTheSelectedArg0Logs', { arg0: ids.length })
        : $t('system.texts.clearAllScheduledTaskLogs'),
    async onOk() {
      await clearSystemCronLogApi(ids);
      message.success($t('system.texts.scheduledTaskLogsCleanedUp'));
      await loadData();
    },
  });
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item :label="$t('system.texts.taskName')">
          <a-input v-model:value="searchForm.taskName" allow-clear />
        </a-form-item>
        <a-form-item :label="$t('system.texts.status')">
          <a-select v-model:value="searchForm.status" allow-clear style="width: 120px">
            <a-select-option :value="0">{{ $t('system.texts.running') }}</a-select-option>
            <a-select-option :value="1">{{ $t('system.texts.succeeded') }}</a-select-option>
            <a-select-option :value="2">{{ $t('system.texts.failed') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button
            type="primary"
            @click="
              pagination.current = 1;
              loadData();
            "
          >
            {{ $t('system.texts.search2') }}
          </a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">{{ $t('system.texts.scheduledTaskLogs') }}</span>
        <a-button v-access:code="'system:cron-log:clear'" danger @click="clearLogs">
          {{
            selectedRowKeys.length
              ? $t('system.texts.deleteSelectedArg0', { arg0: selectedRowKeys.length })
              : $t('system.texts.clearLogs')
          }}
        </a-button>
      </div>
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
        }"
        :row-selection="{
          selectedRowKeys,
          onChange: (keys: string[]) => (selectedRowKeys = keys),
        }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : record.status === 2 ? 'red' : 'blue'">
              {{
                record.status === 1
                  ? $t('system.texts.succeeded')
                  : record.status === 2
                    ? $t('system.texts.failed')
                    : $t('system.texts.running')
              }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button size="small" type="link" @click="showDetail(record)">
              {{ $t('system.texts.details') }}
            </a-button>
            <a-button
              v-if="record.status === 2"
              v-access:code="'system:cron-log:retry'"
              size="small"
              type="link"
              @click="retry(record)"
            >
              {{ $t('system.texts.retry') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal
      v-model:open="detailOpen"
      :footer="null"
      :title="$t('system.texts.scheduledTaskLogDetails')"
      width="680px"
    >
      <a-descriptions v-if="detail" :column="1" bordered size="small">
        <a-descriptions-item :label="$t('system.texts.taskName')">
          {{ detail.taskName }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.invocationTarget')">
          {{ detail.invokeTarget }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.status')">
          {{
            detail.status === 1
              ? $t('system.texts.succeeded')
              : detail.status === 2
                ? $t('system.texts.failed')
                : $t('system.texts.running')
          }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.duration')">
          {{ detail.duration }} ms
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.startTime')">
          {{ detail.startedAt }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.endTime')">
          {{ detail.finishedAt || '-' }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.retrySource')">
          {{ detail.retryOf === '0' ? '-' : detail.retryOf }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.errorMessage')">
          <pre class="m-0 max-h-64 whitespace-pre-wrap break-all">{{ detail.error || '-' }}</pre>
        </a-descriptions-item>
      </a-descriptions>
    </a-modal>
  </div>
</template>
