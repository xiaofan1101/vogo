<script lang="ts" setup>
import type { Dayjs } from 'dayjs';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  cancelExecutionApi,
  type ExecutionStatus,
  type ExecutionTriggerType,
  getExecutionsApi,
  getJobOptionsApi,
  type JobCenterApi,
  retryExecutionApi,
} from '#/api/job-center';
import BusinessDataView from '#/components/business-data-view.vue';
import { $t } from '#/locales';
import { createHistoryDateRangePresets } from '#/utils/date-picker-presets';

import { formatDuration, statusColor, statusText } from '../shared';
import ExecutionDetailDrawer from './detail-drawer.vue';

defineOptions({ name: 'TaskCenterExecutions' });

const historyDateRangePresets = computed(() => createHistoryDateRangePresets());
const { hasAccessByCodes } = useAccess();
const canManageScripts = computed(() => hasAccessByCodes(['job-center:job:script']));
const loading = ref(false);
const errorMessage = ref('');
const executions = ref<JobCenterApi.Execution[]>([]);
const jobs = ref<JobCenterApi.JobOption[]>([]);
const currentExecution = ref<JobCenterApi.Execution>();
const detailOpen = ref(false);
const startedRange = ref<[Dayjs, Dayjs]>();
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  jobId: undefined as string | undefined,
  status: undefined as ExecutionStatus | undefined,
  triggerType: undefined as ExecutionTriggerType | undefined,
});

const columns = computed(() => [
  { dataIndex: 'jobName', title: $t('task-center.executions.job'), width: 230 },
  { dataIndex: 'triggerType', title: $t('task-center.executions.triggerType'), width: 125 },
  { dataIndex: 'progress', title: $t('task-center.executions.progress'), width: 170 },
  { dataIndex: 'durationMs', title: $t('task-center.executions.duration'), width: 110 },
  { dataIndex: 'startedAt', title: $t('task-center.executions.startedAt'), width: 180 },
  { dataIndex: 'error', title: $t('task-center.executions.error'), ellipsis: true, width: 300 },
  { dataIndex: 'status', title: $t('task-center.common.status'), width: 115 },
  { fixed: 'right' as const, key: 'action', title: $t('task-center.common.actions'), width: 190 },
]);

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    const data = await getExecutionsApi({
      jobId: filters.jobId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      startedFrom: startedRange.value?.[0].toISOString(),
      startedTo: startedRange.value?.[1].toISOString(),
      status: filters.status,
      triggerType: filters.triggerType,
    });
    executions.value = data.items;
    pagination.total = data.total;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

function search() {
  pagination.current = 1;
  loadData();
}

function reset() {
  filters.jobId = undefined;
  filters.status = undefined;
  filters.triggerType = undefined;
  startedRange.value = undefined;
  search();
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

function showDetail(record: JobCenterApi.Execution) {
  currentExecution.value = record;
  detailOpen.value = true;
}

function canRetry(record: JobCenterApi.Execution) {
  return (
    ['cancelled', 'failed', 'timed_out'].includes(record.status) &&
    (record.handlerType === 'http' || canManageScripts.value)
  );
}

function cancel(record: JobCenterApi.Execution) {
  Modal.confirm({
    content: $t('task-center.executions.cancelConfirm'),
    title: $t('task-center.executions.cancel'),
    async onOk() {
      await cancelExecutionApi(record.id);
      message.success($t('task-center.executions.cancelRequested'));
      await loadData();
    },
  });
}

function retry(record: JobCenterApi.Execution) {
  Modal.confirm({
    content: $t('task-center.executions.retryConfirm'),
    title: $t('task-center.executions.retry'),
    async onOk() {
      const result = await retryExecutionApi(record.id);
      message.success($t('task-center.executions.retryCreated', { id: result.executionId }));
      await loadData();
    },
  });
}

onMounted(async () => {
  try {
    const [, jobResult] = await Promise.all([loadData(), getJobOptionsApi()]);
    jobs.value = jobResult.items;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  }
});

function handleDataViewChange() {
  pagination.current = 1;
  void loadData();
}
</script>

<template>
  <BusinessDataView
    resource="job-center:execution"
    :resources="[
      'job-center:execution',
      'job-center:shard',
      'job-center:attempt',
      'job-center:log',
    ]"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <div class="p-4">
      <div class="mb-4 flex items-center justify-between">
        <div>
          <h1 class="text-xl font-semibold">{{ $t('task-center.executions.title') }}</h1>
          <p class="mt-1 text-sm text-muted-foreground">
            {{ $t('task-center.executions.description') }}
          </p>
        </div>
        <a-button :loading="loading" @click="loadData">
          {{ $t('task-center.common.refresh') }}
        </a-button>
      </div>

      <a-card class="mb-4">
        <a-form layout="inline">
          <a-form-item :label="$t('task-center.executions.job')">
            <a-select
              v-model:value="filters.jobId"
              :options="
                jobs.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id }))
              "
              allow-clear
              show-search
              style="width: 240px"
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.common.status')">
            <a-select
              v-model:value="filters.status"
              :options="
                [
                  'queued',
                  'dispatching',
                  'running',
                  'succeeded',
                  'failed',
                  'timed_out',
                  'cancelling',
                  'cancelled',
                  'skipped',
                ].map((value) => ({ label: $t(`task-center.status.${value}`), value }))
              "
              allow-clear
              style="width: 150px"
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.executions.triggerType')">
            <a-select
              v-model:value="filters.triggerType"
              :options="
                ['cron', 'fixed_interval', 'fixed_delay', 'manual', 'api', 'parent', 'retry'].map(
                  (value) => ({ label: $t(`task-center.options.trigger.${value}`), value }),
                )
              "
              allow-clear
              style="width: 170px"
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.executions.startedRange')">
            <a-range-picker
              v-model:value="startedRange"
              :presets="historyDateRangePresets"
              show-time
            />
          </a-form-item>
          <a-form-item>
            <a-space>
              <a-button type="primary" @click="search">
                {{ $t('task-center.common.search') }}
              </a-button>
              <a-button @click="reset">{{ $t('task-center.common.reset') }}</a-button>
            </a-space>
          </a-form-item>
        </a-form>
      </a-card>

      <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
      <a-card>
        <a-table
          :columns="columns"
          :data-source="executions"
          :loading="loading"
          :pagination="{
            current: pagination.current,
            pageSize: pagination.pageSize,
            showSizeChanger: true,
            showTotal: (total: number) => $t('task-center.common.total', { total }),
            total: pagination.total,
          }"
          :scroll="{ x: 1350 }"
          row-key="id"
          size="middle"
          @change="tableChange"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'jobName'">
              <div class="font-medium">{{ record.jobName }}</div>
              <div class="font-mono text-xs text-muted-foreground">{{ record.jobCode }}</div>
            </template>
            <template v-else-if="column.dataIndex === 'triggerType'">
              {{ $t(`task-center.options.trigger.${record.triggerType}`) }}
            </template>
            <template v-else-if="column.dataIndex === 'status'">
              <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
            </template>
            <template v-else-if="column.dataIndex === 'progress'">
              <a-progress :percent="record.progress" size="small" />
              <div class="text-xs text-muted-foreground">
                {{ record.successShards + record.failedShards }} / {{ record.totalShards }}
              </div>
            </template>
            <template v-else-if="column.dataIndex === 'durationMs'">
              {{ formatDuration(record.durationMs) }}
            </template>
            <template v-else-if="column.dataIndex === 'startedAt'">
              {{ record.startedAt || record.scheduledAt || '-' }}
            </template>
            <template v-else-if="column.dataIndex === 'error'">
              <span class="text-red-500">{{ record.error || '-' }}</span>
            </template>
            <template v-else-if="column.key === 'action'">
              <a-button size="small" type="link" @click="showDetail(record)">
                {{ $t('task-center.common.detail') }}
              </a-button>
              <a-button
                v-if="['dispatching', 'queued', 'running'].includes(record.status)"
                v-access:code="'job-center:execution:cancel'"
                danger
                size="small"
                type="link"
                @click="cancel(record)"
              >
                {{ $t('task-center.executions.cancel') }}
              </a-button>
              <a-button
                v-if="canRetry(record)"
                v-access:code="'job-center:execution:retry'"
                size="small"
                type="link"
                @click="retry(record)"
              >
                {{ $t('task-center.executions.retry') }}
              </a-button>
            </template>
          </template>
          <template #emptyText>
            <a-empty :description="$t('task-center.common.empty')" />
          </template>
        </a-table>
      </a-card>

      <ExecutionDetailDrawer v-model:open="detailOpen" :execution="currentExecution" />
    </div>
  </BusinessDataView>
</template>
