<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import {
  getTaskAgentConfigurationsApi,
  getTaskEnvironmentOptionsApi,
  type JobCenterApi,
  saveTaskAgentConfigurationApi,
  setTaskAgentConfigurationStatusApi,
} from '#/api/job-center';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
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

defineOptions({ name: 'TaskCenterConfiguration' });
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

const { hasAccessByCodes } = useAccess();
const canManageScripts = computed(() => hasAccessByCodes(['job-center:job:script']));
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
  trustedExecution: false,
});
const trustedExecutionPermissionMissing = computed(
  () => !canManageScripts.value && !editing.value?.trustedExecution,
);

const environmentOptions = computed(() =>
  environments.value.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);
const columns = computed(() => [
  { dataIndex: 'environmentName', title: $t('task-center.configuration.environment'), width: 220 },
  { dataIndex: 'routeStrategy', title: $t('task-center.configuration.route'), width: 160 },
  { dataIndex: 'blockStrategy', title: $t('task-center.configuration.block'), width: 160 },
  { dataIndex: 'maxConcurrency', title: $t('task-center.configuration.concurrency'), width: 130 },
  { dataIndex: 'trustedExecution', title: $t('task-center.configuration.trusted'), width: 130 },
  { dataIndex: 'revision', title: $t('task-center.configuration.revision'), width: 110 },
  { dataIndex: 'status', title: $t('task-center.common.status'), width: 110 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('task-center.common.actions'), width: 100 },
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
  environments.value = (await getTaskEnvironmentOptionsApi()).items;
}

async function loadConfigurations() {
  loading.value = true;
  try {
    const data = await getTaskAgentConfigurationsApi({
      ...buildListFilterParams(extraFilters),
      environmentId: filters.environmentId,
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

function search() {
  clearBatchSelection();
  pagination.current = 1;
  loadConfigurations();
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadConfigurations();
}

function editConfiguration(item: JobCenterApi.TaskAgentConfiguration) {
  editing.value = item;
  Object.assign(form, {
    blockStrategy: item.blockStrategy,
    id: item.id,
    maxConcurrency: item.maxConcurrency,
    routeStrategy: item.routeStrategy,
    settings: item.settings,
    trustedExecution: item.trustedExecution,
  });
  settingsText.value = JSON.stringify(item.settings, null, 2);
  editorOpen.value = true;
}

async function saveConfiguration() {
  if (
    form.trustedExecution &&
    !editing.value?.trustedExecution &&
    trustedExecutionPermissionMissing.value
  ) {
    message.warning($t('task-center.configuration.trustedPermissionRequired'));
    return;
  }
  let settings: Record<string, unknown>;
  try {
    const parsed = JSON.parse(settingsText.value || '{}');
    if (!parsed || Array.isArray(parsed) || typeof parsed !== 'object') throw new Error();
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
    await saveTaskAgentConfigurationApi({ ...form, settings });
    message.success($t('task-center.configuration.saved'));
    editorOpen.value = false;
    await Promise.all([loadConfigurations(), loadEnvironments()]);
  } finally {
    saving.value = false;
  }
}

onMounted(async () => {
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
  <div class="p-4">
    <div class="mb-4">
      <h1 class="text-xl font-semibold">{{ $t('task-center.configuration.title') }}</h1>
      <p class="mt-1 text-sm text-muted-foreground">
        {{ $t('task-center.configuration.description') }}
      </p>
    </div>

    <a-card class="mb-4">
      <ListPageToolbar class="mb-4">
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
                v-model="extraFilters"
                :fields="completeFilterFields"
                @search="search"
              />
            </a-form-item>
            <a-form-item>
              <a-button type="primary" @click="search">
                {{ $t('task-center.common.search') }}
</a-button><a-button class="ml-2" @click="reset">{{ $t('listFilter.reset') }}</a-button>
            </a-form-item>
          </a-form>
        </template>
        <template #actions>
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
      </ListPageToolbar>
    </a-card>

    <a-card>
      <a-table
        :columns="columns"
        :data-source="configurations"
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
        @change="tableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'environmentName'">
            <div class="font-medium">{{ record.environmentName }}</div>
            <div class="font-mono text-xs text-muted-foreground">{{ record.environmentCode }}</div>
          </template>
          <template v-else-if="column.dataIndex === 'routeStrategy'">
            {{ $t(`task-center.options.route.${record.routeStrategy}`) }}
          </template>
          <template v-else-if="column.dataIndex === 'blockStrategy'">
            {{ $t(`task-center.options.block.${record.blockStrategy}`) }}
          </template>
          <template v-else-if="column.dataIndex === 'trustedExecution'">
            <a-tag :color="record.trustedExecution ? 'orange' : 'default'">
              {{
                record.trustedExecution
                  ? $t('task-center.configuration.yes')
                  : $t('task-center.configuration.no')
              }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'job-center:configuration:manage'"
              :checked="record.status === 'enabled'"
              :request="(checked: boolean) => changeStatus(record, checked)"
            />
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button
              v-access:code="'job-center:configuration:manage'"
              size="small"
              type="link"
              @click="editConfiguration(record)"
            >
              {{ $t('task-center.configuration.edit') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal
      v-model:open="editorOpen"
      :confirm-loading="saving"
      :title="$t('task-center.configuration.edit')"
      width="760px"
      @ok="saveConfiguration"
    >
      <a-form :label-col="{ span: 7 }" :model="form">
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
        <a-form-item :label="$t('task-center.configuration.trusted')" data-field="trustedExecution">
          <a-switch
            v-model:checked="form.trustedExecution"
            :disabled="trustedExecutionPermissionMissing && !form.trustedExecution"
          />
          <div class="text-xs text-muted-foreground">
            {{ $t('task-center.configuration.trustedHint') }}
          </div>
          <div v-if="trustedExecutionPermissionMissing" class="text-xs text-red-500">
            {{ $t('task-center.configuration.trustedPermissionRequired') }}
          </div>
        </a-form-item>
        <a-form-item :label="$t('task-center.configuration.settings')" data-field="settings">
          <a-textarea v-model:value="settingsText" :rows="10" class="font-mono" />
          <div class="text-xs text-muted-foreground">
            {{ $t('task-center.configuration.settingsHint') }}
          </div>
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
