<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { CronApi } from '#/api/system/cron';

import { computed, reactive, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  confirmCronLogApi,
  getCronHandlersApi,
  getCronLogApi,
  getCronLogDetailApi,
  retryCronLogApi,
} from '#/api/system/cron';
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
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { withNote } from '#/utils/list-text';

import { CRON_EXECUTION_STATUS_VALUES, cronExecutionStatus, cronHandlerLabel } from './cron-status';

defineOptions({ name: 'CronLogDrawer' });
const props = defineProps<{
  task?: CronApi.Item;
}>();
const { listExport, setListExport } = useListExport();
const tableExport = provideTableExport();
const { hasAccessByCodes } = useAccess();
const open = defineModel<boolean>('open', { default: false });
const loading = ref(false);
const dataSource = ref<CronApi.LogItem[]>([]);
const detailOpen = ref(false);
const detail = ref<CronApi.LogItem>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const listTotal = useListTotal();
const searchForm = reactive({
  invokeTarget: undefined as string | undefined,
  status: undefined as number | undefined,
  taskName: '',
});
const confirmOpen = ref(false);
const confirming = ref(false);
const confirmIds = ref<string[]>([]);
const confirmForm = reactive({ remark: '', result: 'failed' as CronApi.ConfirmParams['result'] });

function openConfirm(ids: string[]) {
  confirmIds.value = [...ids];
  confirmForm.result = 'failed';
  confirmForm.remark = '';
  confirmOpen.value = true;
}

// 结果未知的执行由人工核对后标记：确认失败的可以再重试，确认成功的不再重试。
async function submitConfirm() {
  if (confirmIds.value.length === 0 || confirming.value) return;
  if (!confirmForm.remark.trim()) {
    message.warning($t('system.texts.enterConfirmRemark'));
    return;
  }
  confirming.value = true;
  try {
    await confirmCronLogApi({
      ids: confirmIds.value,
      remark: confirmForm.remark.trim(),
      result: confirmForm.result,
    });
    message.success($t('system.texts.operationSuccessful'));
    confirmOpen.value = false;
    await refresh();
  } finally {
    confirming.value = false;
  }
}

const executionStatuses = computed(() =>
  CRON_EXECUTION_STATUS_VALUES.map((value) => ({
    label: $t(cronExecutionStatus(value).labelKey),
    value,
  })),
);
function executionStatus(status: number) {
  const found = cronExecutionStatus(status);
  return { color: found.color, label: $t(found.labelKey) };
}

// 未指定任务时查看全部执行记录（含已删除任务），按执行时的任务名称和调用目标筛选。
const handlerOptions = ref<{ label: string; value: string }[]>([]);
async function loadHandlers() {
  const result = await getCronHandlersApi();
  handlerOptions.value = result.items.map((value) => ({
    label: cronHandlerLabel(value),
    value,
  }));
}

const columns = computed(() => [
  ...(props.task
    ? []
    : [
        {
          fixed: 'left' as const,
          dataIndex: 'taskName',
          ellipsis: true,
          title: $t('system.texts.taskName'),
          width: LIST_WIDTH.name,
        },
        {
          dataIndex: 'invokeTarget',
          ellipsis: true,
          title: $t('system.texts.invocationTarget'),
          width: 200,
        },
      ]),
  { dataIndex: 'error', title: $t('system.texts.errorMessage'), ellipsis: true, width: 320 },
  {
    align: 'right' as const,
    dataIndex: 'duration',
    title: $t('system.texts.durationMs'),
    width: 110,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'startedAt',
    title: $t('system.texts.startTime'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('system.texts.cronQueuedAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(2, 170),
]);

// 快速切换任务时，较早的请求可能后返回；只采用最后一次请求的结果。
const canBatch = computed(() => hasAccessByCodes(['system:cron:log-retry']));
const {
  clearSelection: clearBatchSelection,
  loadingAction: batchLoading,
  selectedIds: batchIds,
  rowSelection: batchSelection,
} = useTableBatchSelection<CronApi.LogItem>({
  onSuccess: () => loadData(),
  getCheckboxProps: (row) => ({ disabled: row.status !== 5 }),
});
async function loadData() {
  listExport.value = undefined;
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      invokeTarget: props.task ? undefined : applied.value.invokeTarget,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.status,
      taskId: props.task?.id,
      taskName: props.task ? undefined : applied.value.taskName.trim() || undefined,
    };
    const data = await getCronLogApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('cron_log', listParams, data, ['taskId']);
    dataSource.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getCronLogApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

function handleTableChange(page: TablePaginationConfig) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? pagination.pageSize;
  loadData();
}

function handleReset() {
  sorting.reset();
  searchForm.status = undefined;
  searchForm.taskName = '';
  searchForm.invokeTarget = undefined;
  handleSearch();
}

const {
  sorting,
  applied,
  refresh,
  search: handleSearch,
} = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => searchForm,
  load: loadData,
  pagination,
});

async function showDetail(record: CronApi.LogItem) {
  const result = await getCronLogDetailApi(record.id);
  detail.value = result.item;
  detailOpen.value = true;
}

function retry(record: CronApi.LogItem) {
  Modal.confirm({
    title: $t('system.texts.retryTask'),
    content: $t('system.texts.retryArg0', { arg0: record.taskName }),
    async onOk() {
      await retryCronLogApi(record.id);
      message.success($t('system.texts.taskRetryCompleted'));
      await refresh();
    },
  });
}

watch(
  [open, () => props.task?.id],
  ([isOpen]) => {
    sorting.reset(true);
    listExport.value = undefined;
    if (!isOpen) {
      return;
    }

    detailOpen.value = false;
    if (!props.task && handlerOptions.value.length === 0) void loadHandlers();
    handleReset();
  },
  { flush: 'post' },
);
</script>

<template>
  <a-drawer
    v-model:open="open"
    :destroy-on-close="true"
    :title="
      task
        ? $t('system.texts.scheduledTaskLogsForArg0', { arg0: task.name })
        : $t('system.texts.allCronLogs')
    "
    width="min(1000px, 96vw)"
  >
    <ListPageToolbar class="mb-4">
      <template v-if="canBatch" #batch
        ><TableBatchActions
          :busy="loading"
          :selected-count="batchIds.length"
          :loading-action="batchLoading"
          @clear="clearBatchSelection"
          ><a-button
            :disabled="!batchIds.length || loading || confirming"
            @click="openConfirm(batchIds)"
            >{{ $t('system.texts.confirmResult') }}</a-button
          ></TableBatchActions
        ></template
      >
      <template #search>
        <a-form layout="inline" @submit.prevent="handleSearch">
          <template v-if="!task">
            <a-input
              v-model:value="searchForm.taskName"
              allow-clear
              :placeholder="$t('system.texts.taskName')"
              style="width: 160px"
            />
            <a-select
              v-model:value="searchForm.invokeTarget"
              allow-clear
              :options="handlerOptions"
              :placeholder="$t('system.texts.invocationTarget')"
              style="width: 220px"
            />
          </template>
          <a-select
            v-model:value="searchForm.status"
            allow-clear
            :placeholder="$t('system.texts.status')"
            style="width: 130px"
          >
            <a-select-option
              v-for="item in executionStatuses"
              :key="item.value"
              :value="item.value"
            >
              {{ item.label }}
            </a-select-option>
          </a-select>
          <a-form-item>
            <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
          </a-form-item>
        </a-form>
      </template>
      <template #actions>
        <TableExportButton v-if="listExport" :list-export="listExport" :registry="tableExport" />
      </template>
    </ListPageToolbar>

    <a-table
      :sorting="sorting"
      sort-resource="cronLog"
      :row-selection="canBatch ? batchSelection : undefined"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showSizeChanger: true,
        showTotal: listTotal.text,
      }"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'status'">
          <a-tag :color="executionStatus(record.status).color">
            {{ executionStatus(record.status).label }}
          </a-tag>
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            { key: 'showDetail', label: $t('system.texts.details'), run: () => showDetail(record) },
            {
              key: 'retry',
              label: $t('system.texts.retry'),
              access: 'system:cron:log-retry',
              visible: Boolean(record.status === 2),
              run: () => retry(record),
            },
            {
              key: 'openConfirm',
              label: $t('system.texts.confirmResult'),
              access: 'system:cron:log-retry',
              visible: Boolean(record.status === 5),
              run: () => openConfirm([record.id]),
            },
          ]"
        />
      </template>
    </a-table>

    <a-modal
      v-model:open="detailOpen"
      :footer="null"
      :title="$t('system.texts.scheduledTaskLogDetails')"
      width="680px"
    >
      <a-alert
        v-if="detail?.status === 5"
        class="mb-4"
        show-icon
        type="warning"
        :message="$t('system.texts.cronUnknownHint')"
      />
      <a-descriptions v-if="detail" :column="1" bordered size="small">
        <a-descriptions-item :label="$t('system.texts.taskName')">
          {{ detail.taskName }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.invocationTarget')">
          {{ detail.invokeTarget }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.status')">
          {{ executionStatus(detail.status).label }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.duration')">
          {{ detail.duration }} ms
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.startTime')">
          {{ formatDateTime(detail.startedAt) || '-' }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.endTime')">
          {{ formatDateTime(detail.finishedAt) || '-' }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.retrySource')">
          {{ detail.retryOf === '0' ? '-' : detail.retryOf }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.errorMessage')">
          <pre class="m-0 max-h-64 whitespace-pre-wrap break-all">{{ detail.error || '-' }}</pre>
        </a-descriptions-item>
        <a-descriptions-item
          v-if="detail.confirmedBy !== '0'"
          :label="$t('system.texts.confirmRemark')"
        >
          {{ withNote(detail.confirmRemark, formatDateTime(detail.confirmedAt)) }}
        </a-descriptions-item>
      </a-descriptions>
    </a-modal>

    <a-modal
      centered
      v-model:open="confirmOpen"
      :confirm-loading="confirming"
      :title="$t('system.texts.confirmResult')"
      @ok="submitConfirm"
    >
      <a-alert class="mb-4" :message="$t('system.texts.cronConfirmHint')" show-icon type="info" />
      <a-form layout="vertical">
        <a-form-item :label="$t('system.texts.checkedResult')">
          <div v-if="confirmIds.length > 1">
            {{ $t('operations.common.selectedCount', { count: confirmIds.length }) }}
          </div>
          <a-radio-group v-model:value="confirmForm.result">
            <a-radio value="failed">{{ $t('system.texts.failed') }}</a-radio>
            <a-radio value="succeeded">{{ $t('system.texts.succeeded') }}</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item :label="$t('system.texts.confirmRemark')" required>
          <a-textarea
            v-model:value="confirmForm.remark"
            data-test="confirm-remark"
            :maxlength="255"
            :rows="3"
          />
        </a-form-item>
      </a-form>
    </a-modal>
  </a-drawer>
</template>
