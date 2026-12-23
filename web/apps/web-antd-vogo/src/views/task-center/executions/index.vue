<script lang="ts" setup>
import type { ExecutionTriggerType, JobCenterApi } from '#/api/job-center';

import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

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

import { useTaskListReturn } from '../list-return';
import { formatDuration, statusColor, statusText } from '../shared';
import ExecutionDetailDrawer from './detail-drawer.vue';

defineOptions({ name: 'JobCenterExecutions' });
const { listExport, setListExport } = useListExport();
const route = useRoute();
const router = useRouter();
const statusFilters = [
  'active',
  'abnormal',
  'queued',
  'dispatching',
  'running',
  'succeeded',
  'failed',
  'timed_out',
  'cancelling',
  'cancelled',
  'skipped',
] as const;
let pendingDetailId: string | undefined;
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
  createdFrom: undefined as string | undefined,
  createdTo: undefined as string | undefined,
  executionId: '',
  jobId: undefined as string | undefined,
  status: undefined as JobCenterApi.ExecutionListParams['status'],
  triggerType: undefined as ExecutionTriggerType | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'jobName',
    title: $t('task-center.executions.job'),
    width: 230,
  },
  { dataIndex: 'id', title: $t('task-center.alertEvents.execution'), width: LIST_WIDTH.id },
  { dataIndex: 'error', title: $t('task-center.executions.error'), ellipsis: true, width: 240 },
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
    dataIndex: 'queuedMs',
    title: $t('task-center.executions.queuedMs'),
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
  { dataIndex: 'status', title: $t('task-center.common.status'), width: 115 },
  { dataIndex: 'createdAt', title: $t('task-center.common.createdAt'), width: LIST_WIDTH.dateTime },
  createActionColumn(3),
]);

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  errorMessage.value = '';
  try {
    const [startedFrom, startedTo] = getInclusiveFilterRange(applied.value.startedRange) || [];
    const listParams = {
      createdFrom: applied.value.filters.createdFrom,
      createdTo: applied.value.filters.createdTo,
      executionId: applied.value.filters.executionId.trim() || undefined,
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
    if (pendingDetailId) {
      const record = data.items.find((item) => item.id === pendingDetailId);
      pendingDetailId = undefined;
      if (record) showDetail(record);
    }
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

const { apply, applied, beginRequest, refresh, search } = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => ({ filters, startedRange: startedRange.value }),
  load: loadData,
  pagination,
});
const listReturn = useTaskListReturn('executions', applied, pagination, apply);

function routeString(name: string) {
  const value = route.query[name];
  return typeof value === 'string' ? value : undefined;
}

const showBack = computed(() => {
  const back = history.state?.back;
  return (
    route.path === '/task-center/executions' &&
    typeof back === 'string' &&
    /^\/task-center\/(?:alerts|executions|jobs|overview)(?:\?|$)/.test(back)
  );
});
function applyEntry() {
  detailOpen.value = false;
  filters.jobId = routeString('jobId');
  filters.executionId = routeString('executionId') || '';
  filters.createdFrom = routeString('createdFrom');
  filters.createdTo = routeString('createdTo');
  filters.status = statusFilters.find((item) => item === routeString('status'));
  filters.triggerType = undefined;
  startedRange.value = undefined;
  pendingDetailId = undefined;
  if (
    listReturn.restore((saved) => {
      Object.assign(filters, saved.filters);
      startedRange.value = saved.startedRange;
    })
  )
    return loadData();
  pendingDetailId = filters.executionId;
  return search();
}

function reset() {
  if (Object.keys(route.query).length > 0) {
    return router.replace({ path: route.path });
  }
  return applyEntry();
}

function openExecution(executionId: string) {
  if (route.query.executionId === executionId) return applyEntry();
  listReturn.remember();
  return router.push({ path: '/task-center/executions', query: { executionId } });
}

watch(
  () => route.fullPath,
  () => {
    if (route.path === '/task-center/executions') void applyEntry();
  },
);

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

function showDetail(record: JobCenterApi.Execution) {
  currentExecution.value = record;
  detailOpen.value = true;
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
      message.success(
        $t(
          result.reused ? 'task-center.executions.reused' : 'task-center.executions.retryCreated',
          { id: result.executionId },
        ),
      );
      await openExecution(result.executionId);
    },
  });
}

onMounted(async () => {
  try {
    const [, jobResult] = await Promise.all([applyEntry(), getJobOptionsApi()]);
    jobs.value = jobResult.items;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  }
});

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
  >
    <template #extra
      ><a-button v-if="showBack" @click="router.back()">{{ $t('common.back') }}</a-button></template
    >
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item
          :label="$t('task-center.alertEvents.execution')"
          data-field="id"
          data-field-query
        >
          <a-input v-model:value="filters.executionId" allow-clear style="width: 190px" />
        </a-form-item>
        <a-form-item :label="$t('task-center.executions.job')" data-field="jobId" data-field-query>
          <a-select
            option-filter-prop="label"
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
              statusFilters.map((value) => ({ label: $t(`task-center.status.${value}`), value }))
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
        <a-form-item
          v-if="filters.createdFrom && filters.createdTo"
          :label="$t('task-center.common.createdAt')"
        >
          <a-tag
            closable
            @close="
              filters.createdFrom = filters.createdTo = undefined;
              search();
            "
          >
            {{ formatDateTime(filters.createdFrom) }} ≤ t &lt;
            {{ formatDateTime(filters.createdTo) }}
          </a-tag>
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
      :scroll="{ x: 'max-content' }"
      row-key="id"
      size="middle"
      @change="tableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'jobName'">
          <div class="truncate" :title="record.jobName">{{ record.jobName }}</div>
        </template>
        <template v-else-if="column.dataIndex === 'id'">
          <a-button type="link" class="!px-0" @click="showDetail(record)">{{ record.id }}</a-button>
        </template>
        <template v-else-if="column.dataIndex === 'triggerType'">
          {{ $t(`task-center.options.trigger.${record.triggerType}`) }}
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'progress'">
          <span v-if="!Number.isFinite(record.progress)">—</span>
          <a-progress
            v-else-if="['dispatching', 'running', 'queued', 'cancelling'].includes(record.status)"
            :percent="record.progress"
            status="normal"
            size="small"
          />
          <span v-else>{{ record.progress }}%</span>
        </template>
        <template v-else-if="column.key === 'completedShards'">
          <template
            v-if="
              [record.successShards, record.failedShards, record.totalShards].every(Number.isFinite)
            "
          >
            {{ record.successShards + record.failedShards }} / {{ record.totalShards }}
          </template>
          <span v-else>—</span>
        </template>
        <template v-else-if="column.dataIndex === 'durationMs'">
          {{ record.startedAt ? formatDuration(record.durationMs) : '—' }}
        </template>
        <template v-else-if="column.dataIndex === 'queuedMs'">
          {{ formatDuration(record.queuedMs) }}
        </template>
        <template v-else-if="column.dataIndex === 'createdAt'">
          {{ formatDateTime(record.createdAt) || '—' }}
        </template>
        <template v-else-if="column.dataIndex === 'startedAt'">
          {{ formatDateTime(record.startedAt) || '-' }}
        </template>
        <template v-else-if="column.dataIndex === 'error'">
          <a-tooltip v-if="record.error" :title="record.error"
            ><span class="block truncate text-red-500">{{ record.error }}</span></a-tooltip
          >
          <span v-else>—</span>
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
              visible: Boolean(record.canRetry),
              run: () => retry(record),
            },
          ]"
        />
      </template>
      <template #emptyText>
        <a-empty :description="$t('task-center.common.empty')" />
      </template>
    </a-table>

    <ExecutionDetailDrawer
      v-model:open="detailOpen"
      :execution="currentExecution"
      @open-execution="openExecution"
    />
  </BusinessDataView>
</template>
