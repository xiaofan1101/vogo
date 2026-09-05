<script lang="ts" setup>
import { computed, reactive, ref, watch } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  clearCronLogApi,
  type CronApi,
  getCronLogApi,
  getCronLogDetailApi,
  retryCronLogApi,
} from '#/api/system/cron';
import { $t } from '#/locales';

defineOptions({ name: 'CronLogDrawer' });

const props = defineProps<{
  task?: CronApi.Item;
}>();

const open = defineModel<boolean>('open', { default: false });
const loading = ref(false);
const dataSource = ref<CronApi.LogItem[]>([]);
const selectedRowKeys = ref<string[]>([]);
const detailOpen = ref(false);
const detail = ref<CronApi.LogItem>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ status: undefined as number | undefined });

const columns = computed(() => [
  { dataIndex: 'error', title: $t('system.texts.errorMessage'), ellipsis: true, width: 320 },
  { dataIndex: 'duration', title: $t('system.texts.durationMs'), width: 110 },
  { dataIndex: 'startedAt', title: $t('system.texts.startTime'), width: 180 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 90 },
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 140 },
]);

async function loadData() {
  if (!props.task) {
    dataSource.value = [];
    pagination.total = 0;
    return;
  }
  loading.value = true;
  try {
    const data = await getCronLogApi({
      invokeTarget: props.task.invokeTarget,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      taskName: props.task.name,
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

function handleSearch() {
  pagination.current = 1;
  loadData();
}

async function showDetail(record: CronApi.LogItem) {
  detail.value = (await getCronLogDetailApi(record.id)).item;
  detailOpen.value = true;
}

function retry(record: CronApi.LogItem) {
  Modal.confirm({
    title: $t('system.texts.retryTask'),
    content: $t('system.texts.retryArg0', { arg0: record.taskName }),
    async onOk() {
      await retryCronLogApi(record.id);
      message.success($t('system.texts.taskRetryCompleted'));
      await loadData();
    },
  });
}

function clearSelectedLogs() {
  const ids = selectedRowKeys.value;
  if (ids.length === 0) {
    return;
  }
  Modal.confirm({
    title: $t('system.texts.cleanUpScheduledTaskLogs'),
    content: $t('system.texts.deleteTheSelectedArg0Logs', { arg0: ids.length }),
    async onOk() {
      await clearCronLogApi(ids);
      message.success($t('system.texts.scheduledTaskLogsCleanedUp'));
      await loadData();
    },
  });
}

watch(
  [open, () => props.task?.id],
  ([isOpen]) => {
    if (!isOpen) {
      return;
    }
    pagination.current = 1;
    searchForm.status = undefined;
    detailOpen.value = false;
    loadData();
  },
  { flush: 'post' },
);
</script>

<template>
  <a-drawer
    v-model:open="open"
    :destroy-on-close="true"
    :title="$t('system.texts.scheduledTaskLogsForArg0', { arg0: task?.name || '-' })"
    width="min(1000px, 96vw)"
  >
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <a-space>
        <a-select
          v-model:value="searchForm.status"
          allow-clear
          :placeholder="$t('system.texts.status')"
          style="width: 130px"
        >
          <a-select-option :value="0">{{ $t('system.texts.running') }}</a-select-option>
          <a-select-option :value="1">{{ $t('system.texts.succeeded') }}</a-select-option>
          <a-select-option :value="2">{{ $t('system.texts.failed') }}</a-select-option>
        </a-select>
        <a-button type="primary" @click="handleSearch">
          {{ $t('system.texts.search2') }}
        </a-button>
        <a-button @click="loadData">{{ $t('system.texts.refresh') }}</a-button>
      </a-space>
      <a-button
        v-access:code="'system:cron:log-clear'"
        danger
        :disabled="selectedRowKeys.length === 0"
        @click="clearSelectedLogs"
      >
        {{ $t('system.texts.deleteSelectedArg0', { arg0: selectedRowKeys.length }) }}
      </a-button>
    </div>

    <a-table
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showSizeChanger: true,
        showTotal: (total: number) => $t('system.texts.arg0Items', { arg0: total }),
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
            v-access:code="'system:cron:log-retry'"
            size="small"
            type="link"
            @click="retry(record)"
          >
            {{ $t('system.texts.retry') }}
          </a-button>
        </template>
      </template>
    </a-table>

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
  </a-drawer>
</template>
