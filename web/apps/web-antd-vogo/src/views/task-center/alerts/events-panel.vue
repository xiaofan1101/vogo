<script lang="ts" setup>
import type { AlertChannel, AlertDeliveryStatus, JobCenterApi } from '#/api/job-center';

import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  cancelAlertEventApi,
  getAlertEventsApi,
  getAlertRulesApi,
  retryAlertEventApi,
} from '#/api/job-center';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { provideTableExport } from '#/components/resizable-table/table-export';
import TableExportButton from '#/components/resizable-table/table-export-button.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { alertChannelLabel, alertChannelOptions } from '#/utils/code-labels';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { useTaskListReturn } from '../list-return';
import { statusColor, statusText } from '../shared';

defineOptions({ name: 'TaskAlertEventsPanel' });
const props = defineProps<{ jobs: JobCenterApi.JobOption[] }>();
const { listExport, setListExport } = useListExport();
const tableExport = provideTableExport();
const { hasAccessByCodes } = useAccess();
const loading = ref(false);
const errorMessage = ref('');
const events = ref<JobCenterApi.AlertEvent[]>([]);
const rules = ref<JobCenterApi.AlertRule[]>([]);
const listTotal = useListTotal();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  showTotal: listTotal.text,
  total: 0,
});
const filters = reactive({
  channel: undefined as AlertChannel | undefined,
  executionId: '',
  jobId: undefined as string | undefined,
  ruleId: undefined as string | undefined,
  status: undefined as AlertDeliveryStatus | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'ruleName',
    title: $t('task-center.alertEvents.rule'),
    width: LIST_WIDTH.name,
  },
  { dataIndex: 'jobName', title: $t('task-center.alertEvents.job'), width: 220 },
  { dataIndex: 'jobCode', title: $t('task-center.jobs.code'), width: 190 },
  {
    dataIndex: 'executionId',
    title: $t('task-center.alertEvents.execution'),
    width: LIST_WIDTH.id,
  },
  { dataIndex: 'eventType', title: $t('task-center.alertEvents.eventType'), width: 110 },
  { dataIndex: 'channel', title: $t('task-center.alertEvents.channel'), width: 100 },
  { dataIndex: 'receiver', title: $t('task-center.alertEvents.receiver'), width: 220 },
  {
    dataIndex: 'retryCount',
    align: 'right' as const,
    title: $t('task-center.alertEvents.retryCount'),
    width: 100,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'scheduledAt',
    title: $t('task-center.alertEvents.scheduledAt'),
    width: LIST_WIDTH.dateTime,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'sentAt',
    title: $t('task-center.alertEvents.sentAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'errorMessage', title: $t('task-center.alertEvents.error'), width: 220 },
  { dataIndex: 'status', title: $t('task-center.common.status'), width: LIST_WIDTH.status },
  createActionColumn(1),
]);

async function loadAllRules() {
  const items: JobCenterApi.AlertRule[] = [];
  let page = 1;
  let total = 1;
  while (items.length < total) {
    const result = await getAlertRulesApi({ page, pageSize: 100 });
    items.push(...result.items);
    total = result.total;
    if (result.items.length === 0) break;
    page += 1;
  }
  rules.value = items;
}

const router = useRouter();
const canListExecutions = computed(() => hasAccessByCodes(['job-center:execution:list']));
const canBatch = computed(() => hasAccessByCodes(['job-center:alert:manage']));
const {
  clearSelection: clearBatchSelection,
  loadingAction: batchLoading,
  allSelected,
  selectedIds: batchIds,
  rowSelection: batchSelection,
  handleBatchAction,
} = useTableBatchSelection<JobCenterApi.AlertEvent>({
  onSuccess: () => loadData(),
  getCheckboxProps: (row) => ({ disabled: row.status !== 'failed' && row.status !== 'queued' }),
});
async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  errorMessage.value = '';
  try {
    const listParams = {
      channel: applied.value.channel,
      executionId: applied.value.executionId.trim() || undefined,
      jobId: applied.value.jobId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      ruleId: applied.value.ruleId,
      status: applied.value.status,
    };
    const result = await getAlertEventsApi(listParams);
    if (!isCurrent()) return;
    setListExport('alert_event', listParams, result);

    events.value = result.items;
    pagination.total = result.total;
    listTotal.update(result, (options) =>
      getAlertEventsApi({ ...listParams, exactTotal: true }, options),
    );
  } catch {
    if (!isCurrent()) return;
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

const { apply, applied, beginRequest, refresh, search } = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => filters,
  load: loadData,
  pagination,
});
const listReturn = useTaskListReturn('alerts', applied, pagination, apply);

function reset() {
  filters.channel = undefined;
  filters.executionId = '';
  filters.jobId = undefined;
  filters.ruleId = undefined;
  filters.status = undefined;
  search();
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

function retry(record: JobCenterApi.AlertEvent) {
  Modal.confirm({
    content: $t('task-center.alertEvents.retryConfirm'),
    title: $t('task-center.alertEvents.retry'),
    async onOk() {
      await retryAlertEventApi([record.id]);
      message.success($t('task-center.alertEvents.retryQueued'));
      await refresh();
    },
  });
}

function cancel(record: JobCenterApi.AlertEvent) {
  Modal.confirm({
    content: $t('task-center.alertEvents.cancelConfirm'),
    title: $t('task-center.alertEvents.cancel'),
    async onOk() {
      await cancelAlertEventApi([record.id]);
      message.success($t('task-center.alertEvents.cancelled'));
      await refresh();
    },
  });
}

function viewExecution(executionId: string) {
  listReturn.remember();
  void router.push({ path: '/task-center/executions', query: { executionId } });
}
onMounted(async () => {
  listReturn.restore((saved) => Object.assign(filters, saved));
  try {
    await Promise.all([loadAllRules(), loadData()]);
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  }
});
</script>

<template>
  <section>
    <h2 class="mb-3 text-base font-semibold">{{ $t('task-center.alertEvents.title') }}</h2>
    <a-alert
      class="mb-4"
      :message="$t('task-center.alertEvents.description')"
      show-icon
      type="info"
    />
    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
    <ListPageToolbar class="mb-4">
      <template v-if="canBatch" #batch
        ><TableBatchActions
          :busy="loading"
          :selected-count="batchIds.length"
          :loading-action="batchLoading"
          @clear="clearBatchSelection"
          :actions="[
            {
              key: 'retry',
              label: $t('task-center.alertEvents.retry'),
              disabled: !allSelected((row) => row.status === 'failed'),
              run: () => handleBatchAction(retryAlertEventApi),
            },
            {
              key: 'cancel',
              label: $t('operations.common.batchCancelPending'),
              danger: true,
              disabled: !allSelected((row) => row.status === 'queued'),
              run: () => handleBatchAction((ids) => cancelAlertEventApi(ids, true)),
            },
          ]"
      /></template>
      <template #search>
        <a-form layout="inline" @submit.prevent="search">
          <a-form-item :label="$t('task-center.alertEvents.rule')">
            <a-select
              option-filter-prop="label"
              v-model:value="filters.ruleId"
              :options="rules.map((item) => ({ label: item.name, value: item.id }))"
              allow-clear
              show-search
              style="width: 190px"
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.alertEvents.job')">
            <a-select
              option-filter-prop="label"
              v-model:value="filters.jobId"
              :options="props.jobs.map((item) => ({ label: item.name, value: item.id }))"
              allow-clear
              show-search
              style="width: 190px"
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.alertEvents.execution')">
            <a-input v-model:value="filters.executionId" allow-clear style="width: 190px" />
          </a-form-item>
          <a-form-item :label="$t('task-center.alertEvents.channel')">
            <a-select
              v-model:value="filters.channel"
              :options="alertChannelOptions()"
              allow-clear
              style="width: 120px"
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.common.status')">
            <a-select
              v-model:value="filters.status"
              :options="
                ['queued', 'sending', 'sent', 'failed', 'cancelled'].map((value) => ({
                  label: $t(`task-center.status.${value}`),
                  value,
                }))
              "
              allow-clear
              style="width: 130px"
            />
          </a-form-item>
          <a-form-item>
            <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
          </a-form-item>
        </a-form>
      </template>
      <template #actions>
        <TableExportButton v-if="listExport" :list-export="listExport" :registry="tableExport" />
      </template>
    </ListPageToolbar>

    <a-table
      :row-selection="canBatch ? batchSelection : undefined"
      :columns="columns"
      :data-source="events"
      :loading="loading"
      :pagination="pagination"
      :scroll="{ x: 1900 }"
      row-key="id"
      size="small"
      @change="tableChange"
    >
      <template #bodyCell="{ column, record }">
        <template
          v-if="
            column.dataIndex === 'executionId' &&
            canListExecutions &&
            record.executionId &&
            record.executionId !== '0'
          "
        >
          <a-button type="link" class="!px-0" @click="viewExecution(record.executionId)">{{
            record.executionId
          }}</a-button>
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'channel'">
          {{ alertChannelLabel(record.channel) }}
        </template>
        <template v-else-if="column.dataIndex === 'eventType'">
          {{ $t(`task-center.status.${record.eventType}`) }}
        </template>
        <template v-else-if="column.dataIndex === 'errorMessage'">
          <a-tooltip v-if="record.errorMessage" :title="record.errorMessage">
            <span class="block truncate">{{ record.errorMessage }}</span>
          </a-tooltip>
          <span v-else>-</span>
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'retry',
              label: $t('task-center.alertEvents.retry'),
              access: 'job-center:alert:manage',
              visible: Boolean(record.status === 'failed'),
              run: () => retry(record),
            },
            {
              key: 'cancel',
              label: $t('task-center.alertEvents.cancel'),
              access: 'job-center:alert:manage',
              visible: Boolean(record.status === 'queued' || record.status === 'sending'),
              danger: true,
              run: () => cancel(record),
            },
          ]"
        />
      </template>
    </a-table>
  </section>
</template>
