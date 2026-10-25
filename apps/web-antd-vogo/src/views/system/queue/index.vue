<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { Modal } from 'ant-design-vue';

import {
  cancelQueueItemApi,
  getQueueListApi,
  getQueueOverviewApi,
  retryQueueItemApi,
  type SystemOperationsApi,
} from '#/api/system/operations';
import { $t } from '#/locales';

import { queueItemActions, queueStatusOptions } from '../operation-actions';

defineOptions({ name: 'SystemQueueOperations' });

const loading = ref(false);
const overview = ref<SystemOperationsApi.QueueOverviewItem[]>([]);
const rows = ref<SystemOperationsApi.QueueItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const search = reactive({ queue: '', status: undefined as string | undefined });
const statusOptions = computed(() => queueStatusOptions(search.queue));

const SECONDS_PER_MINUTE = 60;
const SECONDS_PER_HOUR = 3600;
const SECONDS_PER_DAY = 86_400;
const columns = computed(() => [
  { dataIndex: 'id', title: 'ID', width: 170 },
  { dataIndex: 'subject', title: $t('operations.queue.subject'), width: 260 },
  { dataIndex: 'retryCount', title: $t('operations.common.retryCount'), width: 100 },
  { dataIndex: 'error', title: $t('operations.common.error'), width: 300 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 110 },
  { dataIndex: 'createdAt', title: $t('operations.common.createdAt'), width: 180 },
  { dataIndex: 'updatedAt', title: $t('operations.common.updatedAt'), width: 180 },
  { key: 'action', title: $t('operations.common.actions'), width: 160 },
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
  pagination.current = 1;
  loadData();
}

async function loadData() {
  loading.value = true;
  try {
    overview.value = (await getQueueOverviewApi()).items;
    // 没有任务中心权限时，任务中心的队列不会出现在概览里，改选第一个可见队列。
    if (!overview.value.some((item) => item.queue === search.queue)) {
      search.queue = overview.value[0]?.queue ?? '';
      search.status = undefined;
    }
    if (!search.queue) {
      rows.value = [];
      pagination.total = 0;
      return;
    }
    const listData = await getQueueListApi({
      ...search,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    rows.value = listData.items;
    pagination.total = listData.total;
  } finally {
    loading.value = false;
  }
}

function retry(record: SystemOperationsApi.QueueItem) {
  Modal.confirm({
    content: $t('operations.queue.retryConfirm', { subject: record.subject }),
    title: $t('operations.common.confirm'),
    onOk: async () => {
      await retryQueueItemApi(record.queue, record.id);
      await loadData();
    },
  });
}

function cancel(record: SystemOperationsApi.QueueItem) {
  Modal.confirm({
    content: $t('operations.queue.cancelConfirm', { subject: record.subject }),
    okType: 'danger',
    title: $t('operations.common.confirm'),
    onOk: async () => {
      await cancelQueueItemApi(record.queue, record.id);
      await loadData();
    },
  });
}

onMounted(loadData);
</script>

<template>
  <div v-access:code="'system:queue:list'" class="p-4">
    <h1 class="mb-4 text-xl font-semibold">{{ $t('operations.queue.title') }}</h1>
    <a-row class="mb-4" :gutter="[16, 16]">
      <a-col v-for="item in overview" :key="item.queue" :xs="24" :md="12" :xl="8">
        <a-card
          class="cursor-pointer"
          :title="queueName(item.queue)"
          size="small"
          @click="selectQueue(item.queue)"
        >
          <a-row :gutter="8">
            <a-col :span="6">
              <a-statistic :title="$t('operations.queue.total')" :value="item.total" />
</a-col><a-col :span="6">
              <a-statistic :title="$t('operations.queue.pending')" :value="item.pending" />
</a-col><a-col :span="6">
              <a-statistic
                :title="$t('operations.queue.processing')"
                :value="item.processing"
              />
</a-col><a-col :span="6">
              <a-statistic :title="$t('operations.queue.failed')" :value="item.failed" />
            </a-col>
          </a-row>
          <div v-if="item.oldestPendingSeconds > 0" class="mt-3 text-sm text-orange-600">
            {{ $t('operations.queue.oldestBacklog') }}：{{ backlogText(item.oldestPendingSeconds) }}
          </div>
          <a-alert v-if="item.latestError" class="mt-3" :message="item.latestError" type="error" />
        </a-card>
      </a-col>
    </a-row>
    <a-card>
      <a-space class="mb-4" wrap>
        <a-select
          :value="search.queue"
          style="width: 220px"
          @change="(queue: any) => selectQueue(String(queue))"
        >
          <a-select-option v-for="item in overview" :key="item.queue" :value="item.queue">
            {{ queueName(item.queue) }}
          </a-select-option>
        </a-select>
        <a-select
          v-model:value="search.status"
          :placeholder="$t('operations.common.status')"
          allow-clear
          data-test="queue-status-filter"
          style="width: 140px"
        >
          <a-select-option v-for="item in statusOptions" :key="item" :value="item">
            {{ statusName(item) }}
          </a-select-option>
        </a-select>
        <a-button
          @click="
            pagination.current = 1;
            loadData();
          "
        >
          {{ $t('operations.common.search') }}
</a-button><a-button :loading="loading" @click="loadData">
          {{ $t('operations.common.refresh') }}
        </a-button>
      </a-space>
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="{ ...pagination, showSizeChanger: true }"
        row-key="id"
        @change="
          (page: any) => {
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
          <template v-else-if="column.key === 'action'">
            <a-space>
              <a-button
                v-if="queueItemActions(record.queue, record.status, record).retry"
                v-access:code="'system:queue:retry'"
                size="small"
                type="link"
                @click="retry(record)"
              >
                {{ $t('operations.common.retry') }}
</a-button><a-button
                v-if="queueItemActions(record.queue, record.status, record).cancel"
                v-access:code="'system:queue:cancel'"
                size="small"
                type="link"
                @click="cancel(record)"
              >
                {{ $t('operations.common.cancel') }}
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
