<script lang="ts" setup>
import type { JobCenterApi } from '#/api/job-center';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { message } from 'ant-design-vue';

import {
  getTaskAgentConfigurationsApi,
  getTaskEnvironmentOptionsApi,
  setTaskAgentConfigurationStatusApi,
  updateTaskAgentConfigurationApi,
} from '#/api/job-center';
import BusinessDataView from '#/components/business-data-view.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

import { useTaskListReturn } from '../list-return';

defineOptions({ name: 'JobCenterConfiguration' });
const router = useRouter();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('taskConfiguration', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'status',
    label: $t('listFilter.status'),
    kind: 'select',
    options: [
      { label: $t('listFilter.enabled'), value: 'enabled' },
      { label: $t('listFilter.disabled'), value: 'disabled' },
    ],
  },
]);

const loading = ref(false);
const saving = ref(false);
const editorOpen = ref(false);
const defaultTaskSettings = {
  diagnosticIntervalSeconds: 30,
  diagnosticRetentionDays: 30,
};
const configurations = ref<JobCenterApi.TaskAgentConfiguration[]>([]);
const environments = ref<JobCenterApi.TaskEnvironmentOption[]>([]);
const editing = ref<JobCenterApi.TaskAgentConfiguration>();
const settingsText = ref(JSON.stringify(defaultTaskSettings, null, 2));
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({ environmentId: undefined as string | undefined });
const form = reactive<JobCenterApi.TaskAgentConfigurationSaveParams>({
  blockStrategy: 'serial',
  id: '',
  maxConcurrency: 100,
  routeStrategy: 'round_robin',
  settings: defaultTaskSettings,
});

const environmentOptions = computed(() =>
  environments.value.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'environmentName',
    title: $t('task-center.configuration.environment'),
    width: 220,
  },
  { dataIndex: 'environmentCode', title: $t('listFilter.fields.environmentCode'), width: 180 },
  { dataIndex: 'routeStrategy', title: $t('task-center.configuration.route'), width: 190 },
  { dataIndex: 'blockStrategy', title: $t('task-center.configuration.block'), width: 190 },
  {
    align: 'right' as const,
    dataIndex: 'maxConcurrency',
    title: $t('task-center.configuration.concurrency'),
    width: 160,
  },
  { dataIndex: 'revision', title: $t('task-center.configuration.revision'), width: 190 },
  { dataIndex: 'status', title: $t('task-center.common.status'), width: 110 },
  ...createAuditColumns(),
  createActionColumn(2),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<JobCenterApi.TaskAgentConfiguration>({
  onSuccess: loadConfigurations,
  statusRequest: setTaskAgentConfigurationStatusApi,
});

async function loadEnvironments() {
  const data = await getTaskEnvironmentOptionsApi();
  environments.value = data.items;
}

async function loadConfigurations() {
  loading.value = true;
  try {
    const data = await getTaskAgentConfigurationsApi({
      ...buildListFilterParams(applied.value.extraFilters),
      environmentId: applied.value.filters.environmentId,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    configurations.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

async function changeStatus(record: JobCenterApi.TaskAgentConfiguration, checked: boolean) {
  await setTaskAgentConfigurationStatusApi([record.id], checked);
  await loadConfigurations();
  message.success($t('operations.common.operationSuccess'));
}

const { apply, applied, refresh, search } = useListQuery({
  filters: () => ({ filters, extraFilters }),
  load: loadConfigurations,
  pagination,
  clearSelection: clearBatchSelection,
});
const listReturn = useTaskListReturn('configuration', applied, pagination, apply);

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadConfigurations();
}

function openNodes(environmentId: string) {
  listReturn.remember();
  void router.push({ path: '/agent-manager/nodes', query: { environmentId, agentType: 'task' } });
}
function editConfiguration(item: JobCenterApi.TaskAgentConfiguration) {
  editing.value = item;
  Object.assign(form, {
    blockStrategy: item.blockStrategy,
    id: item.id,
    maxConcurrency: item.maxConcurrency,
    routeStrategy: item.routeStrategy,
    settings: item.settings,
  });
  settingsText.value = JSON.stringify(item.settings, null, 2);
  editorOpen.value = true;
}

async function saveConfiguration() {
  let settings: Record<string, unknown>;
  try {
    const parsed = JSON.parse(settingsText.value || '{}');
    if (!parsed || Array.isArray(parsed) || typeof parsed !== 'object') {
      throw new Error('settings must be a JSON object');
    }
    settings = parsed;
  } catch {
    message.warning($t('task-center.configuration.invalidSettings'));
    return;
  }
  if (Object.keys(settings).some((key) => key.startsWith('__vogo'))) {
    message.warning($t('task-center.configuration.reservedSettings'));
    return;
  }
  saving.value = true;
  try {
    await updateTaskAgentConfigurationApi({ ...form, settings });
    message.success($t('task-center.configuration.saved'));
    editorOpen.value = false;
    await Promise.all([loadConfigurations(), loadEnvironments()]);
  } finally {
    saving.value = false;
  }
}

onMounted(async () => {
  listReturn.restore((saved) => {
    Object.assign(filters, saved.filters);
    Object.assign(extraFilters, saved.extraFilters);
  });
  await Promise.all([loadEnvironments(), loadConfigurations()]);
});
function reset() {
  resetListFilters(extraFilters);
  filters.environmentId = undefined;
  search();
}
useFieldAccess('agent-manager:configuration');
</script>

<template>
  <BusinessDataView
    :description="$t('task-center.configuration.description')"
    :title="$t('task-center.configuration.title')"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="$t('task-center.configuration.environment')">
          <a-select
            v-model:value="filters.environmentId"
            :options="environmentOptions"
            allow-clear
            style="width: 260px"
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
    <template #batch>
      <TableBatchActions
        allow-status
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="job-center:configuration:manage"
        @clear="clearBatchSelection"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
    </template>
    <a-table
      :columns="columns"
      :data-source="configurations"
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
      @change="tableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'routeStrategy'">
          {{ $t(`task-center.options.route.${record.routeStrategy}`) }}
        </template>
        <template v-else-if="column.dataIndex === 'blockStrategy'">
          {{ $t(`task-center.options.block.${record.blockStrategy}`) }}
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'job-center:configuration:manage'"
            :checked="record.status === 'enabled'"
            :request="(checked: boolean) => changeStatus(record, checked)"
          />
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'editConfiguration',
              label: $t('agent-manager.common.edit'),
              access: 'job-center:configuration:manage',
              run: () => editConfiguration(record),
            },
            {
              key: 'nodes',
              label: $t('task-center.configuration.nodes'),
              access: 'agent-manager:node:list',
              visible: Boolean(record.environmentId),
              run: () => openNodes(record.environmentId),
            },
          ]"
        />
      </template>
    </a-table>

    <FormDrawer
      icon="lucide:sliders-horizontal"
      v-model:open="editorOpen"
      :confirm-loading="saving"
      :title="$t('task-center.configuration.edit')"
      @ok="saveConfiguration"
    >
      <a-form layout="vertical" :model="form">
        <FormSection>
          <a-form-item :label="$t('task-center.configuration.environment')">
            <a-input :value="editing?.environmentName" disabled />
          </a-form-item>
          <a-form-item :label="$t('task-center.configuration.route')" data-field="routeStrategy">
            <a-select
              v-model:value="form.routeStrategy"
              :options="
                [
                  'first',
                  'last',
                  'round_robin',
                  'random',
                  'consistent_hash',
                  'lfu',
                  'lru',
                  'failover',
                  'busyover',
                  'sharding_broadcast',
                ].map((value) => ({ label: $t(`task-center.options.route.${value}`), value }))
              "
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.configuration.block')" data-field="blockStrategy">
            <a-select
              v-model:value="form.blockStrategy"
              :options="
                ['serial', 'discard_later', 'cover_early'].map((value) => ({
                  label: $t(`task-center.options.block.${value}`),
                  value,
                }))
              "
            />
          </a-form-item>
          <a-form-item
            :label="$t('task-center.configuration.concurrency')"
            data-field="maxConcurrency"
          >
            <a-input-number v-model:value="form.maxConcurrency" :max="100000" :min="1" />
          </a-form-item>
          <a-form-item
            class="field-wide"
            :label="$t('task-center.configuration.settings')"
            data-field="settings"
          >
            <a-textarea v-model:value="settingsText" :rows="10" class="font-mono" />
            <div class="text-xs text-muted-foreground">
              {{ $t('task-center.configuration.settingsHint') }}
            </div>
          </a-form-item>
        </FormSection>
      </a-form>
    </FormDrawer>
  </BusinessDataView>
</template>
