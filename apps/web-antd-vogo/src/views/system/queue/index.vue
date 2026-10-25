<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import {
  cancelQueueItemApi,
  getQueueListApi,
  getQueueOverviewApi,
  retryQueueItemApi,
  type SystemOperationsApi,
} from '#/api/system/operations';
import { $t } from '#/locales';

import { queueItemActions } from '../operation-actions';

defineOptions({ name: 'SystemQueueOperations' });

const loading = ref(false);
const overview = ref<SystemOperationsApi.QueueOverviewItem[]>([]);
const rows = ref<SystemOperationsApi.QueueItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const search = reactive({ queue: 'job_execution', status: undefined as string | undefined });
const columns = computed(() => [
  { dataIndex: 'id', title: 'ID', width: 170 },
  { dataIndex: 'subject', title: $t('operations.queue.subject'), width: 260 },
  { dataIndex: 'retryCount', title: $t('operations.common.retryCount'), width: 100 },
  { dataIndex: 'error', title: $t('operations.common.error'), width: 300 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 110 },
  { dataIndex: 'updatedAt', title: $t('operations.common.updatedAt'), width: 180 },
  { key: 'action', title: $t('operations.common.actions'), width: 160 },
]);

async function loadData() {
  loading.value = true;
  try {
    overview.value = (await getQueueOverviewApi()).items;
    // 没有任务中心权限时，任务中心的队列不会出现在概览里，改选第一个可见队列。
    if (!overview.value.some((item) => item.queue === search.queue)) {
      search.queue = overview.value[0]?.queue ?? '';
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

async function retry(record: SystemOperationsApi.QueueItem) {
  await retryQueueItemApi(record.queue, record.id);
  await loadData();
}
async function cancel(record: SystemOperationsApi.QueueItem) {
  await cancelQueueItemApi(record.queue, record.id);
  await loadData();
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
          :title="item.name"
          size="small"
          @click="
            search.queue = item.queue;
            pagination.current = 1;
            loadData();
          "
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
          <a-alert v-if="item.latestError" class="mt-3" :message="item.latestError" type="error" />
        </a-card>
      </a-col>
    </a-row>
    <a-card>
      <a-space class="mb-4" wrap>
        <a-select
          v-model:value="search.queue"
          style="width: 220px"
          @change="
            pagination.current = 1;
            loadData();
          "
        >
          <a-select-option v-for="item in overview" :key="item.queue" :value="item.queue">
            {{ item.name }}
          </a-select-option>
        </a-select>
        <a-select
          v-model:value="search.status"
          :placeholder="$t('operations.common.status')"
          allow-clear
          style="width: 140px"
        >
          <a-select-option
            v-for="item in [
              'queued',
              'dispatching',
              'running',
              'sending',
              'pending',
              'provisioning',
              'processing',
              'succeeded',
              'sent',
              'failed',
              'timed_out',
              'cancelled',
            ]"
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
</a-button><a-button :loading="loading" @click="loadData">
          {{ $t('operations.common.refresh') }}
        </a-button>
      </a-space>
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        @change="
          (page: any) => {
            pagination.current = page.current || 1;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'action'">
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
