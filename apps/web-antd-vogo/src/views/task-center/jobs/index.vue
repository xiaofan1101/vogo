<script lang="ts" setup>
import type { JobCenterApi, JobStatus } from '#/api/job-center';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  deleteJobApi,
  getJobOptionsApi,
  getJobsApi,
  getTaskEnvironmentOptionsApi,
  setJobStatusApi,
  triggerJobApi,
} from '#/api/job-center';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowMore from '#/components/table-row-more.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

import { isScriptHandler, statusColor, statusText } from '../shared';
import AlertRuleDrawer from './alert-rule-drawer.vue';
import JobEditorDrawer from './editor-drawer.vue';

defineOptions({ name: 'JobCenterJobs' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('job', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'triggerType',
    label: $t('listFilter.triggerType'),
    kind: 'select',
    options: ['cron', 'fixed_interval', 'fixed_delay', 'none'].map((value) => ({
      label: $t(`task-center.options.trigger.${value}`),
      value,
    })),
  },
]);

const { hasAccessByCodes } = useAccess();
const canManageScripts = computed(() => hasAccessByCodes(['job-center:job:script']));

const loading = ref(false);
const errorMessage = ref('');
const jobs = ref<JobCenterApi.Job[]>([]);
const referenceJobs = ref<JobCenterApi.JobOption[]>([]);
const environments = ref<JobCenterApi.TaskEnvironmentOption[]>([]);
const currentJob = ref<JobCenterApi.Job>();
const editorOpen = ref(false);
const alertRuleOpen = ref(false);
const triggerOpen = ref(false);
const triggering = ref(false);
const triggeringJob = ref<JobCenterApi.Job>();
const triggerParamsText = ref('{}');
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  environmentId: undefined as string | undefined,
  keyword: '',
  status: undefined as JobStatus | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('task-center.jobs.name'),
    width: LIST_WIDTH.name,
  },
  { dataIndex: 'environmentName', title: $t('task-center.jobs.environment'), width: 190 },
  { dataIndex: 'triggerType', title: $t('task-center.jobs.scheduleType'), width: 130 },
  { dataIndex: 'schedule', title: $t('task-center.jobs.schedule'), width: 180 },
  { dataIndex: 'handlerType', title: $t('task-center.jobs.handler'), width: 180 },
  {
    dataIndex: 'nextTriggerAt',
    title: $t('task-center.jobs.nextTriggerAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('task-center.common.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('task-center.common.actions'), width: 220 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
  selectedRows: batchSelectedRows,
} = useTableBatchSelection<JobCenterApi.Job>({
  deleteRequest: deleteJobApi,
  onSuccess: jobSaved,
  statusRequest: setJobStatusApi,
});
async function loadEnvironments() {
  const data = await getTaskEnvironmentOptionsApi();
  environments.value = data.items;
}

async function loadReferenceJobs() {
  const data = await getJobOptionsApi();
  referenceJobs.value = data.items;
}

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  errorMessage.value = '';
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      environmentId: applied.value.filters.environmentId,
      keyword: applied.value.filters.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.filters.status,
    };
    const data = await getJobsApi(listParams);
    if (!isCurrent()) return;
    setListExport('job', listParams, data);

    jobs.value = data.items;
    pagination.total = data.total;
  } catch {
    if (!isCurrent()) return;
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

const { applied, beginRequest, refresh, search } = useListQuery({
  filters: () => ({ filters, extraFilters }),
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function reset() {
  resetListFilters(extraFilters);
  filters.environmentId = undefined;
  filters.keyword = '';
  filters.status = undefined;
  search();
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

function edit(record?: JobCenterApi.Job) {
  currentJob.value = record;
  editorOpen.value = true;
}

async function jobSaved() {
  await Promise.all([loadData(), loadReferenceJobs()]);
}

async function changeStatus(record: JobCenterApi.Job, enabled: boolean) {
  await setJobStatusApi([record.id], enabled);
  message.success($t('task-center.jobs.statusChanged'));
  await loadData();
}

function trigger(record: JobCenterApi.Job) {
  triggeringJob.value = record;
  triggerParamsText.value = '{}';
  triggerOpen.value = true;
}

async function confirmTrigger() {
  if (!triggeringJob.value) return;
  let params: Record<string, unknown>;
  try {
    const parsed = JSON.parse(triggerParamsText.value || '{}');
    if (!parsed || Array.isArray(parsed) || typeof parsed !== 'object') {
      throw new Error('trigger params must be a JSON object');
    }
    params = parsed;
  } catch {
    message.warning($t('task-center.validation.triggerParams'));
    return;
  }
  triggering.value = true;
  try {
    const result = await triggerJobApi(
      triggeringJob.value.id,
      globalThis.crypto.randomUUID(),
      params,
    );
    message.success($t('task-center.jobs.triggered', { id: result.executionId }));
    triggerOpen.value = false;
  } finally {
    triggering.value = false;
  }
}

function remove(record: JobCenterApi.Job) {
  Modal.confirm({
    content: $t('task-center.jobs.deleteConfirm', { name: record.name }),
    title: $t('task-center.jobs.delete'),
    async onOk() {
      await deleteJobApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('task-center.jobs.deleted'));
      await Promise.all([loadData(), loadReferenceJobs()]);
    },
  });
}

const apiRouter = useRouter();
function showApiCredential() {
  void apiRouter.push('/api-management/tokens');
}

function scheduleText(record: JobCenterApi.Job) {
  if (record.triggerType === 'cron') return record.cronExpression || '-';
  if (['fixed_delay', 'fixed_interval'].includes(record.triggerType)) {
    return `${record.intervalSeconds} s`;
  }
  return $t(`task-center.options.schedule.${record.triggerType}`);
}

function isScriptJob(record: JobCenterApi.Job) {
  return isScriptHandler(record.handlerType);
}

onMounted(async () => {
  try {
    await Promise.all([loadEnvironments(), loadReferenceJobs(), loadData()]);
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  }
});

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('job-center:job');
function moreActions(record: JobCenterApi.Job) {
  return [
    {
      key: 'list',
      access: 'open-api:token:list',
      label: $t('api-management.openManagement'),
      run: () => showApiCredential(),
      visible: Boolean(
        record.apiTriggerEnabled && (!isScriptJob(record) || canManageScripts.value),
      ),
    },
    {
      key: 'delete',
      access: 'job-center:job:delete',
      label: $t('task-center.jobs.delete'),
      run: () => remove(record),
      danger: true,
    },
  ];
}
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('task-center.jobs.title')"
    :description="$t('task-center.jobs.description')"
    resource="job-center:job"
    :resources="['job-center:job', 'job-center:dependency']"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="$t('task-center.jobs.name')" data-field="keyword" data-field-query>
          <a-input v-model:value="filters.keyword" allow-clear />
        </a-form-item>
        <a-form-item
          :label="$t('task-center.jobs.environment')"
          data-field="environmentId"
          data-field-query
        >
          <a-select
            v-model:value="filters.environmentId"
            :options="
              environments.map((item) => ({
                label: `${item.name} (${item.code})`,
                value: item.id,
              }))
            "
            allow-clear
            style="width: 180px"
          />
        </a-form-item>
        <a-form-item :label="$t('task-center.common.status')" data-field="status" data-field-query>
          <a-select
            v-model:value="filters.status"
            :options="[
              { label: $t('task-center.status.enabled'), value: 'enabled' },
              { label: $t('task-center.status.disabled'), value: 'disabled' },
            ]"
            allow-clear
            style="width: 130px"
          />
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            :model-value="extraFilters"
            :fields="completeFilterFields"
            @search="search"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <a-button v-access:code="'job-center:alert:manage'" @click="alertRuleOpen = true">
        {{ $t('task-center.jobs.alertRule') }}
      </a-button>
      <ListCreateButton v-access:code="'job-center:job:add'" @click="edit()">
        {{ $t('task-center.jobs.add') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        allow-disable
        allow-enable
        :enable-disabled="
          !(canManageScripts || batchSelectedRows.every((record) => !isScriptJob(record)))
        "
        delete-access-code="job-center:job:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="job-center:job:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
    </template>
    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />

    <a-table
      :columns="columns"
      :data-source="jobs"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        showSizeChanger: true,
        total: pagination.total,
      }"
      :scroll="{ x: 'max-content' }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="tableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'name'">
          <div class="truncate font-medium" :title="record.name">{{ record.name }}</div>
          <div class="truncate font-mono text-xs text-muted-foreground" :title="record.code">
            {{ record.code }}
          </div>
        </template>
        <template v-else-if="column.dataIndex === 'triggerType'">
          {{ $t(`task-center.options.schedule.${record.triggerType}`) }}
        </template>
        <template v-else-if="column.dataIndex === 'schedule'">
          <span class="font-mono text-xs">{{ scheduleText(record) }}</span>
        </template>
        <template v-else-if="column.dataIndex === 'handlerType'">
          <a-tag>{{ $t(`task-center.options.handler.${record.handlerType}`) }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-if="record.status === 'enabled' || !isScriptJob(record) || canManageScripts"
            v-access:code="'job-center:job:edit'"
            :checked="record.status === 'enabled'"
            :request="(checked: boolean) => changeStatus(record, checked)"
          />
          <a-tag v-else :color="statusColor(record.status)">
            {{ statusText(record.status) }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'nextTriggerAt'">
          {{ formatDateTime(record.nextTriggerAt) || '-' }}
        </template>
        <template v-else-if="column.key === 'action'">
          <a-space :size="2">
            <a-button
              v-if="!isScriptJob(record) || canManageScripts"
              v-access:code="'job-center:job:trigger'"
              size="small"
              type="link"
              @click="trigger(record)"
            >
              {{ $t('task-center.jobs.trigger') }}
            </a-button>
            <a-button
              v-if="!isScriptJob(record) || canManageScripts"
              v-access:code="'job-center:job:edit'"
              size="small"
              type="link"
              @click="edit(record)"
            >
              {{ $t('task-center.jobs.edit') }}
            </a-button>
            <TableRowMore :items="moreActions(record as JobCenterApi.Job)" />
          </a-space>
        </template>
      </template>
      <template #emptyText>
        <a-empty :description="$t('task-center.common.empty')" />
      </template>
    </a-table>

    <JobEditorDrawer
      v-model:open="editorOpen"
      :environments="environments"
      :job="currentJob"
      :jobs="referenceJobs"
      @success="jobSaved"
    />
    <AlertRuleDrawer v-model:open="alertRuleOpen" :jobs="referenceJobs" />

    <a-modal
      v-model:open="triggerOpen"
      :confirm-loading="triggering"
      :title="$t('task-center.jobs.trigger')"
      @ok="confirmTrigger"
    >
      <a-alert
        class="mb-4"
        :message="$t('task-center.jobs.triggerConfirm', { name: triggeringJob?.name })"
        show-icon
        type="info"
      />
      <a-form-item :label="$t('task-center.jobs.triggerParams')">
        <a-textarea v-model:value="triggerParamsText" :rows="8" class="font-mono" />
      </a-form-item>
    </a-modal>
  </BusinessDataView>
</template>
