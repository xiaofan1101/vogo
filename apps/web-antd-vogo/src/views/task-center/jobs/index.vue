<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  deleteJobApi,
  generateJobApiCredentialApi,
  getJobOptionsApi,
  getJobsApi,
  getTaskEnvironmentOptionsApi,
  type JobCenterApi,
  type JobStatus,
  setJobStatusApi,
  triggerJobApi,
} from '#/api/job-center';
import { apiBaseURL } from '#/api/request';
import BusinessDataView from '#/components/business-data-view.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import {
  buildListFilterParams,
  type ListFilterField,
  type ListFilterValues,
  resetListFilters,
} from '#/utils/list-filters';

import { statusColor, statusText } from '../shared';
import AlertRuleDrawer from './alert-rule-drawer.vue';
import JobEditorDrawer from './editor-drawer.vue';

defineOptions({ name: 'TaskCenterJobs' });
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
const scriptHandlerTypes = new Set(['command', 'nodejs', 'php', 'powershell', 'python', 'shell']);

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
const credentialOpen = ref(false);
const credential = ref<JobCenterApi.ApiCredentialResult>();
const credentialJob = ref<JobCenterApi.Job>();
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  environmentId: undefined as string | undefined,
  keyword: '',
  status: undefined as JobStatus | undefined,
});

const columns = computed(() => [
  { dataIndex: 'name', title: $t('task-center.jobs.name'), width: 220 },
  { dataIndex: 'environmentName', title: $t('task-center.jobs.environment'), width: 170 },
  { dataIndex: 'triggerType', title: $t('task-center.jobs.scheduleType'), width: 130 },
  { dataIndex: 'schedule', title: $t('task-center.jobs.schedule'), width: 180 },
  { dataIndex: 'handlerType', title: $t('task-center.jobs.handler'), width: 180 },
  { dataIndex: 'nextTriggerAt', title: $t('task-center.jobs.nextTriggerAt'), width: 180 },
  { dataIndex: 'status', title: $t('task-center.common.status'), width: 100 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('task-center.common.actions'), width: 330 },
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
const credentialEndpoint = computed(() => {
  const base = apiBaseURL.replace(/\/+$/, '');
  const prefix = /^https?:\/\//u.test(base)
    ? base
    : `${globalThis.location?.origin ?? ''}${base.startsWith('/') ? '' : '/'}${base}`;
  return `${prefix}/job/trigger`;
});
const credentialRequestBody = computed(() =>
  JSON.stringify({ params: {}, requestId: globalThis.crypto.randomUUID() }, null, 2),
);
const credentialCurl = computed(() => {
  if (!credential.value?.token) return '';
  return [
    `curl -X POST '${credentialEndpoint.value}'`,
    `  -H 'Authorization: Bearer ${credential.value.token}'`,
    `  -H 'Content-Type: application/json'`,
    `  -d '${credentialRequestBody.value.replaceAll("'", "'\\''")}'`,
  ].join(' \\\n');
});

async function loadEnvironments() {
  environments.value = (await getTaskEnvironmentOptionsApi()).items;
}

async function loadReferenceJobs() {
  referenceJobs.value = (await getJobOptionsApi()).items;
}

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    const data = await getJobsApi({
      ...buildListFilterParams(extraFilters),
      environmentId: filters.environmentId,
      keyword: filters.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: filters.status,
    });
    jobs.value = data.items;
    pagination.total = data.total;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

function search() {
  clearBatchSelection();
  pagination.current = 1;
  loadData();
}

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
    if (!parsed || Array.isArray(parsed) || typeof parsed !== 'object') throw new Error();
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
      message.success($t('task-center.jobs.deleted'));
      await Promise.all([loadData(), loadReferenceJobs()]);
    },
  });
}

async function showApiCredential(record: JobCenterApi.Job) {
  Modal.confirm({
    content: $t('task-center.jobs.apiCredentialConfirm', { name: record.name }),
    title: $t('task-center.jobs.apiCredential'),
    async onOk() {
      credential.value = await generateJobApiCredentialApi(record.id);
      credentialJob.value = record;
      credentialOpen.value = true;
    },
  });
}

function credentialOpenChanged(value: boolean) {
  if (!value) {
    credential.value = undefined;
    credentialJob.value = undefined;
  }
}

async function copyCredential() {
  if (!credential.value?.token) return;
  await navigator.clipboard.writeText(credential.value.token);
  message.success($t('task-center.common.copied'));
}

async function copyText(value: string) {
  if (!value) return;
  await navigator.clipboard.writeText(value);
  message.success($t('task-center.common.copied'));
}

function scheduleText(record: JobCenterApi.Job) {
  if (record.triggerType === 'cron') return record.cronExpression || '-';
  if (['fixed_delay', 'fixed_interval'].includes(record.triggerType)) {
    return `${record.intervalSeconds} s`;
  }
  return $t(`task-center.options.schedule.${record.triggerType}`);
}

function isScriptJob(record: JobCenterApi.Job) {
  return scriptHandlerTypes.has(record.handlerType);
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
</script>

<template>
  <BusinessDataView
    :title="$t('task-center.jobs.title')"
    :description="$t('task-center.jobs.description')"
    resource="job-center:job"
    :resources="['job-center:job', 'job-center:dependency']"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="$t('task-center.jobs.name')">
          <a-input v-model:value="filters.keyword" allow-clear @press-enter="search" />
        </a-form-item>
        <a-form-item :label="$t('task-center.jobs.environment')">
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
        <a-form-item :label="$t('task-center.common.status')">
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
          <ListMoreFilters v-model="extraFilters" :fields="completeFilterFields" @search="search" />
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
    </template>
    <template #actions>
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
        status-access-code="job-center:job:status"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
      <a-space>
        <a-button v-access:code="'job-center:alert:manage'" @click="alertRuleOpen = true">
          {{ $t('task-center.jobs.alertRule') }}
        </a-button>
        <a-button v-access:code="'job-center:job:add'" type="primary" @click="edit()">
          {{ $t('task-center.jobs.add') }}
        </a-button>
      </a-space>
    </template>
    <div class="px-5 pb-5">
      <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />

      <a-table
        :columns="columns"
        :data-source="jobs"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          showSizeChanger: true,
          showTotal: (total: number) => $t('task-center.common.total', { total }),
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
            <div class="font-medium">{{ record.name }}</div>
            <div class="font-mono text-xs text-muted-foreground">{{ record.code }}</div>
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
              v-access:code="'job-center:job:status'"
              :checked="record.status === 'enabled'"
              :request="(checked: boolean) => changeStatus(record, checked)"
            />
            <a-tag v-else :color="statusColor(record.status)">
              {{ statusText(record.status) }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'nextTriggerAt'">
            {{ record.nextTriggerAt || '-' }}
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
              <a-button
                v-if="record.apiTriggerEnabled && (!isScriptJob(record) || canManageScripts)"
                v-access:code="'job-center:job:credential'"
                size="small"
                type="link"
                @click="showApiCredential(record)"
              >
                {{ $t('task-center.jobs.apiCredential') }}
              </a-button>
              <a-button
                v-access:code="'job-center:job:delete'"
                danger
                size="small"
                type="link"
                @click="remove(record)"
              >
                {{ $t('task-center.jobs.delete') }}
              </a-button>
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

      <a-modal
        v-model:open="credentialOpen"
        :footer="null"
        :title="$t('task-center.jobs.apiCredential')"
        width="620px"
        @after-open-change="credentialOpenChanged"
      >
        <a-alert
          class="mb-4"
          :message="$t('task-center.jobs.apiCredentialOnce')"
          show-icon
          type="warning"
        />
        <a-input-group compact>
          <a-input :value="credential?.token" readonly style="width: calc(100% - 90px)" />
          <a-button style="width: 90px" @click="copyCredential">
            {{ $t('task-center.common.copy') }}
          </a-button>
        </a-input-group>
        <a-descriptions class="mt-4" :column="1" bordered size="small">
          <a-descriptions-item :label="$t('task-center.jobs.apiJob')">
            {{ credentialJob?.name }} ({{ credentialJob?.code }})
          </a-descriptions-item>
          <a-descriptions-item :label="$t('task-center.jobs.apiEndpoint')">
            <a-typography-text copyable>{{ credentialEndpoint }}</a-typography-text>
          </a-descriptions-item>
          <a-descriptions-item :label="$t('task-center.jobs.apiAuthorization')">
            Authorization: Bearer &lt;token&gt;
          </a-descriptions-item>
          <a-descriptions-item :label="$t('task-center.jobs.apiRequestBody')">
            <pre class="m-0 whitespace-pre-wrap">{{ credentialRequestBody }}</pre>
          </a-descriptions-item>
        </a-descriptions>
        <div class="mt-4 flex items-center justify-between">
          <strong>{{ $t('task-center.jobs.apiCurl') }}</strong>
          <a-button size="small" @click="copyText(credentialCurl)">
            {{ $t('task-center.common.copy') }}
          </a-button>
        </div>
        <pre
          class="mt-2 max-h-52 overflow-auto whitespace-pre-wrap rounded bg-black p-3 text-xs text-white"
          >{{ credentialCurl }}</pre>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
