<script lang="ts" setup>
import type { ExecutionStatus, ExecutionTriggerType, JobCenterApi } from '#/api/job-center';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  cancelExecutionApi,
  getExecutionsApi,
  getJobOptionsApi,
  retryExecutionApi,
} from '#/api/job-center';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { getInclusiveFilterRange } from '#/utils/list-filters';

import { formatDuration, statusColor, statusText } from '../shared';
import ExecutionDetailDrawer from './detail-drawer.vue';

defineOptions({ name: 'JobCenterExecutions' });
const { listExport, setListExport } = useListExport();
const { hasAccessByCodes } = useAccess();
const canManageScripts = computed(() => hasAccessByCodes(['job-center:job:script']));
const loading = ref(false);
const errorMessage = ref('');
const executions = ref<JobCenterApi.Execution[]>([]);
const exportSelection = useTableExportSelection(() => executions.value.map((row) => row.id));
const jobs = ref<JobCenterApi.JobOption[]>([]);
const currentExecution = ref<JobCenterApi.Execution>();
const detailOpen = ref(false);
const startedRange = ref<[string, string]>();
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const listTotal = useListTotal();
const filters = reactive({
  jobId: undefined as string | undefined,
  status: undefined as ExecutionStatus | undefined,
  triggerType: undefined as ExecutionTriggerType | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'jobName',
    title: $t('task-center.executions.job'),
    width: 230,
  },
  { dataIndex: 'jobCode', title: $t('task-center.jobs.code'), width: 190 },
  { dataIndex: 'triggerType', title: $t('task-center.executions.triggerType'), width: 125 },
  { dataIndex: 'progress', title: $t('task-center.executions.progress'), width: 170 },
  {
    align: 'right' as const,
    key: 'completedShards',
    title: $t('listColumns.completedShards'),
    width: 165,
  },
  {
    align: 'right' as const,
    dataIndex: 'totalShards',
    title: $t('task-center.jobs.shardCount'),
    width: 120,
  },
  {
    align: 'right' as const,
    dataIndex: 'durationMs',
    title: $t('task-center.executions.duration'),
    width: 110,
  },
  {
    dataIndex: 'startedAt',
    title: $t('task-center.executions.startedAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'error', title: $t('task-center.executions.error'), ellipsis: true, width: 300 },
  { dataIndex: 'status', title: $t('task-center.common.status'), width: 115 },
  createActionColumn(3),
]);

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  errorMessage.value = '';
  try {
    const [startedFrom, startedTo] = getInclusiveFilterRange(applied.value.startedRange) || [];
    const listParams = {
      jobId: applied.value.filters.jobId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      startedFrom,
      startedTo,
      status: applied.value.filters.status,
      triggerType: applied.value.filters.triggerType,
    };
    const data = await getExecutionsApi(listParams);
    if (!isCurrent()) return;
    setListExport('execution', listParams, data);

    executions.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getExecutionsApi({ ...listParams, exactTotal: true }, options),
    );
  } catch {
    if (!isCurrent()) return;
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

const { applied, beginRequest, refresh, search } = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => ({ filters, startedRange: startedRange.value }),
  load: loadData,
  pagination,
});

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
      await refresh();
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
      await refresh();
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

useFieldAccess('job-center:execution');
</script>

<template>
  <BusinessDataView
    :export-selection="exportSelection"
    :list-export="listExport"
    :title="$t('task-center.executions.title')"
    :description="$t('task-center.executions.description')"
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
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="$t('task-center.executions.job')" data-field="jobId" data-field-query>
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
        <a-form-item :label="$t('task-center.common.status')" data-field="status" data-field-query>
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
        <a-form-item
          :label="$t('task-center.executions.triggerType')"
          data-field="triggerType"
          data-field-query
        >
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
          <HistoryRangePicker v-model:value="startedRange" />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />

    <a-table
      :row-selection="exportSelection.rowSelection"
      :columns="columns"
      :data-source="executions"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        showSizeChanger: true,
        showTotal: listTotal.text,
        total: pagination.total,
      }"
      :scroll="{ x: 1350 }"
      row-key="id"
      size="middle"
      @change="tableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'triggerType'">
          {{ $t(`task-center.options.trigger.${record.triggerType}`) }}
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'progress'">
          <a-progress :percent="record.progress" size="small" />
        </template>
        <template v-else-if="column.key === 'completedShards'">
          {{ record.successShards + record.failedShards }}
        </template>
        <template v-else-if="column.dataIndex === 'durationMs'">
          {{ formatDuration(record.durationMs) }}
        </template>
        <template v-else-if="column.dataIndex === 'startedAt'">
          {{ formatDateTime(record.startedAt || record.scheduledAt) || '-' }}
        </template>
        <template v-else-if="column.dataIndex === 'error'">
          <span class="text-red-500">{{ record.error || '-' }}</span>
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'showDetail',
              label: $t('task-center.common.detail'),
              run: () => showDetail(record),
            },
            {
              key: 'cancel',
              label: $t('task-center.executions.cancel'),
              access: 'job-center:execution:cancel',
              visible: Boolean(['dispatching', 'queued', 'running'].includes(record.status)),
              danger: true,
              run: () => cancel(record),
            },
            {
              key: 'retry',
              label: $t('task-center.executions.retry'),
              access: 'job-center:execution:retry',
              visible: Boolean(canRetry(record)),
              run: () => retry(record),
            },
          ]"
        />
      </template>
      <template #emptyText>
        <a-empty :description="$t('task-center.common.empty')" />
      </template>
    </a-table>

    <ExecutionDetailDrawer v-model:open="detailOpen" :execution="currentExecution" />
  </BusinessDataView>
</template>
