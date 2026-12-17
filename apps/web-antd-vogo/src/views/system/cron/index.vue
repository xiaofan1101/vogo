<script lang="ts" setup>
import type { CronApi } from '#/api/system/cron';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { deleteCronApi, getCronListApi, runCronApi, setCronStatusApi } from '#/api/system/cron';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

import { cronExecutionStatus } from './cron-status';
import CronEdit from './edit.vue';
import CronLogDrawer from './log-drawer.vue';

defineOptions({ name: 'CronManagement' });
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('cron', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'invokeTarget', label: $t('listFilter.invokeTarget') },
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const dataSource = ref<CronApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<CronApi.Item | undefined>();
const logOpen = ref(false);
const logTask = ref<CronApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: '',
  groupName: '',
  status: undefined as number | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('system.texts.taskName'),
    width: LIST_WIDTH.name,
  },
  { dataIndex: 'groupName', ellipsis: true, title: $t('system.texts.taskGroup'), width: 160 },
  {
    dataIndex: 'invokeTarget',
    title: $t('system.texts.invocationTarget'),
    ellipsis: true,
    width: 320,
  },
  { dataIndex: 'cronExpression', title: $t('system.texts.cronExpression'), width: 180 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'nextTriggerAt',
    title: $t('system.texts.nextRunAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'lastRunStatus', title: $t('listColumns.lastRunStatus'), width: 160 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'lastRunAt',
    title: $t('listColumns.lastRunAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  {
    dataIndex: 'sort',
    align: 'right' as const,
    title: $t('system.texts.sortOrder'),
    width: LIST_WIDTH.sort,
  },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 280 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<CronApi.Item>({
  deleteRequest: deleteCronApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setCronStatusApi(ids, enabled ? 1 : 2),
});

async function loadData() {
  loading.value = true;
  try {
    const data = await getCronListApi({
      ...buildListFilterParams(applied.value.extraFilters),
      groupName: applied.value.searchForm.groupName || undefined,
      name: applied.value.searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.searchForm.status,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

const {
  applied,
  refresh,
  search: handleSearch,
} = useListQuery({
  filters: () => ({ searchForm, extraFilters }),
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function handleReset() {
  resetListFilters(extraFilters);
  searchForm.name = '';
  searchForm.groupName = '';
  searchForm.status = undefined;
  handleSearch();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: CronApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleLogs(record: CronApi.Item) {
  logTask.value = record;
  logOpen.value = true;
}

function handleAllLogs() {
  logTask.value = undefined;
  logOpen.value = true;
}

function handleDelete(record: CronApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteTaskArg0', { arg0: record.name }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteCronApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: CronApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setCronStatusApi([record.id], status);
    record.status = status;
    message.success($t('system.texts.operationSuccessful'));
  } catch {
    // Restore the previous status.
  }
}

function handleRun(record: CronApi.Item) {
  Modal.confirm({
    content: $t('system.texts.runTaskArg0Now', { arg0: record.name }),
    title: $t('system.texts.runNow'),
    async onOk() {
      await runCronApi(record.id);
      message.success($t('system.texts.taskExecutionCompleted'));
    },
  });
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('system:cron');
</script>

<template>
  <BusinessDataView
    :title="$t('system.texts.scheduledTasks')"
    resource="system:cron"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('system.texts.taskName')" data-field="name" data-field-query>
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="$t('system.texts.enterATaskName')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.taskGroup')" data-field="groupName" data-field-query>
          <a-input
            v-model:value="searchForm.groupName"
            allow-clear
            :placeholder="$t('system.texts.enterATaskGroup')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.status')" data-field="status" data-field-query>
          <DictSelect
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            :model-value="extraFilters"
            :fields="completeFilterFields"
            @search="handleSearch"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <a-button v-access:code="'system:cron:log-list'" @click="handleAllLogs">
        {{ $t('system.texts.allCronLogs') }}
      </a-button>
      <ListCreateButton v-access:code="'system:cron:add'" @click="handleAdd">
        {{ $t('system.texts.addScheduledTask') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="system:cron:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="system:cron:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
    </template>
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
      }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'system:cron:edit'"
            :checked="record.status === 1"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>
        <template v-if="column.dataIndex === 'lastRunStatus'">
          <span v-if="record.lastRunStatus === null || record.lastRunStatus === undefined">
            {{ $t('system.texts.neverRun') }}
          </span>
          <a-tooltip v-else :title="record.lastRunError || undefined">
            <a-tag :color="cronExecutionStatus(record.lastRunStatus).color">
              {{ $t(cronExecutionStatus(record.lastRunStatus).labelKey) }}
            </a-tag>
          </a-tooltip>
        </template>
        <template v-if="column.key === 'action'">
          <a-button
            v-access:code="'system:cron:log-list'"
            size="small"
            type="link"
            @click="handleLogs(record)"
          >
            {{ $t('system.texts.logs') }}
          </a-button>
          <a-button
            v-access:code="'system:cron:run'"
            size="small"
            type="link"
            @click="handleRun(record)"
          >
            {{ $t('system.texts.execute') }}
          </a-button>
          <a-button
            v-access:code="'system:cron:edit'"
            size="small"
            type="link"
            @click="handleEdit(record)"
          >
            {{ $t('system.texts.edit') }}
          </a-button>
          <a-button
            v-access:code="'system:cron:delete'"
            danger
            size="small"
            type="link"
            @click="handleDelete(record)"
          >
            {{ $t('system.texts.delete') }}
          </a-button>
        </template>
      </template>
    </a-table>

    <CronEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    <CronLogDrawer v-model:open="logOpen" :task="logTask" />
  </BusinessDataView>
</template>
