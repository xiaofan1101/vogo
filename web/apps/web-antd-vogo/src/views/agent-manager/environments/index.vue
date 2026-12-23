<script lang="ts" setup>
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, onMounted, reactive, ref, watch } from 'vue';

import { useUserStore } from '@vben/stores';

import { message, Modal } from 'ant-design-vue';

import {
  createPlatformRuntimeEnvironmentApi,
  createRuntimeEnvironmentApi,
  deletePlatformRuntimeEnvironmentApi,
  deleteRuntimeEnvironmentApi,
  getPlatformRuntimeEnvironmentsApi,
  getPlatformTenantOptionsApi,
  getRuntimeEnvironmentsApi,
  setPlatformRuntimeEnvironmentStatusApi,
  setRuntimeEnvironmentStatusApi,
  updatePlatformRuntimeEnvironmentApi,
  updateRuntimeEnvironmentApi,
} from '#/api/agent-manager';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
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
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: 'AgentRuntimeEnvironments' });

const userStore = useUserStore();
const isPlatformTenant = computed(() => userStore.userInfo?.tenantId === 'default');
const loading = ref(false);
const saving = ref(false);
const errorMessage = ref('');
const items = ref<AgentManagerApi.RuntimeEnvironment[]>([]);
const editorOpen = ref(false);
const editing = ref<AgentManagerApi.RuntimeEnvironment>();
const tenantOptions = ref<AgentManagerApi.PlatformTenantOption[]>([]);
const selectedTenantId = ref<string>();
const formRef = ref();
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  keyword: '',
  status: undefined as AgentManagerApi.EnabledStatus | undefined,
});
const formState = reactive<AgentManagerApi.RuntimeEnvironmentSaveParams & { tenantId?: string }>({
  code: '',
  description: '',
  enabled: true,
  name: '',
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('agent-manager.environments.name'),
    width: 240,
  },
  {
    dataIndex: 'description',
    title: $t('agent-manager.environments.descriptionField'),
    width: 280,
  },
  { dataIndex: 'code', ellipsis: true, title: $t('agent-manager.environments.code'), width: 180 },
  {
    align: 'right' as const,
    dataIndex: 'onlineCount',
    title: $t('listColumns.onlineNodes'),
    width: 130,
  },
  {
    align: 'right' as const,
    dataIndex: 'nodeCount',
    title: $t('listColumns.nodeCount'),
    width: 130,
  },
  { dataIndex: 'status', title: $t('agent-manager.common.status'), width: 110 },
  ...createAuditColumns(),
  createActionColumn(2),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
  selectedRows: batchSelectedRows,
} = useTableBatchSelection<AgentManagerApi.RuntimeEnvironment>({
  deleteRequest: (ids) => {
    if (isPlatformTenant.value) {
      return deletePlatformRuntimeEnvironmentApi(selectedTenantId.value ?? '', ids);
    }
    return deleteRuntimeEnvironmentApi(ids);
  },
  onSuccess: loadData,
  statusRequest: (ids, enabled) => {
    if (isPlatformTenant.value) {
      return setPlatformRuntimeEnvironmentStatusApi(selectedTenantId.value ?? '', ids, enabled);
    }
    return setRuntimeEnvironmentStatusApi(ids, enabled);
  },
});

async function loadPlatformTenants() {
  if (!isPlatformTenant.value) return;
  const data = await getPlatformTenantOptionsApi();
  tenantOptions.value = data.items;
  if (!tenantOptions.value.some((item) => item.id === selectedTenantId.value)) {
    selectedTenantId.value = tenantOptions.value[0]?.id;
  }
}

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  const sortRequest = sorting.start();
  try {
    const params = {
      keyword: applied.value.keyword || undefined,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.status,
    };
    const tenantId = selectedTenantId.value;
    if (isPlatformTenant.value && !tenantId) {
      items.value = [];
      pagination.total = 0;
      return;
    }
    const data =
      isPlatformTenant.value && tenantId
        ? await getPlatformRuntimeEnvironmentsApi({ ...params, tenantId })
        : await getRuntimeEnvironmentsApi(params);
    if (!sortRequest.accept()) return;
    items.value = data.items;
    pagination.total = data.total;
  } catch {
    if (!sortRequest.current()) return;
    errorMessage.value = $t('agent-manager.common.loadFailed');
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

const { sorting, applied, refresh, search } = useListQuery({
  filters: () => filters,
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function reset() {
  sorting.reset();
  filters.keyword = '';
  filters.status = undefined;
  search();
}

// 选择租户和保存到另一个租户都会改变业务范围，在随后加载前清空原租户的选择和排序。
watch(
  selectedTenantId,
  () => {
    sorting.reset(true);
    clearBatchSelection();
  },
  { flush: 'sync' },
);

function openEditor(item?: AgentManagerApi.RuntimeEnvironment) {
  editing.value = item;
  Object.assign(formState, {
    code: item?.code ?? '',
    description: item?.description ?? '',
    enabled: item ? item.status === 'enabled' : true,
    id: item?.id,
    name: item?.name ?? '',
    tenantId: item?.tenantId || selectedTenantId.value,
  });
  editorOpen.value = true;
}

async function save() {
  if (!(await validateEditorForm(formRef.value))) return;
  saving.value = true;
  try {
    const payload: AgentManagerApi.RuntimeEnvironmentSaveParams = {
      code: formState.code,
      description: formState.description,
      enabled: formState.enabled,
      id: formState.id,
      name: formState.name,
    };
    if (isPlatformTenant.value) {
      const tenantId = formState.tenantId;
      if (!tenantId) return;
      const { id: recordId, ...writeFields } = { ...payload, tenantId };
      await (recordId
        ? updatePlatformRuntimeEnvironmentApi({ ...writeFields, id: recordId })
        : createPlatformRuntimeEnvironmentApi(writeFields));
      selectedTenantId.value = tenantId;
    } else {
      const { id: recordId, ...writeFields } = payload;
      await (recordId
        ? updateRuntimeEnvironmentApi({ ...writeFields, id: recordId })
        : createRuntimeEnvironmentApi(writeFields));
    }
    message.success($t('agent-manager.common.saved'));
    editorOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

async function changeStatus(item: AgentManagerApi.RuntimeEnvironment, enabled: boolean) {
  await (isPlatformTenant.value
    ? setPlatformRuntimeEnvironmentStatusApi(item.tenantId, [item.id], enabled)
    : setRuntimeEnvironmentStatusApi([item.id], enabled));
  message.success($t('agent-manager.common.statusChanged'));
  await loadData();
}

function remove(item: AgentManagerApi.RuntimeEnvironment) {
  Modal.confirm({
    content: $t('agent-manager.environments.deleteConfirm', { name: item.name }),
    title: $t('agent-manager.environments.delete'),
    async onOk() {
      await (isPlatformTenant.value
        ? deletePlatformRuntimeEnvironmentApi(item.tenantId, [item.id])
        : deleteRuntimeEnvironmentApi([item.id]));
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('agent-manager.common.deleted'));
      await loadData();
    },
  });
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

onMounted(async () => {
  // 等选项时表格就显示加载中，免得先闪出空表和「共 0 条」。
  loading.value = true;
  try {
    await loadPlatformTenants();
  } finally {
    loading.value = false;
  }
  await loadData();
});

useFieldAccess('agent-manager:environment');
</script>

<template>
  <BusinessDataView
    :title="$t('agent-manager.environments.title')"
    :description="$t('agent-manager.environments.description')"
    :target-tenant-id="isPlatformTenant ? selectedTenantId : undefined"
    resource="agent-manager:environment"
    @restored="loadData"
    @open-deleted="clearBatchSelection"
  >
    <template #search>
      <a-form
        v-access:code="'agent-manager:environment:list'"
        layout="inline"
        @submit.prevent="search"
      >
        <a-form-item v-if="isPlatformTenant" :label="$t('agent-manager.common.tenant')">
          <a-select
            option-filter-prop="label"
            v-model:value="selectedTenantId"
            :options="
              tenantOptions.map((item) => ({
                label: `${item.name} (${item.id})`,
                value: item.id,
              }))
            "
            :placeholder="$t('agent-manager.environments.selectTenant')"
            show-search
            style="width: 260px"
            @change="loadData"
          />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.common.keyword')"
          data-field="keyword"
          data-field-query
        >
          <a-input v-model:value="filters.keyword" allow-clear />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.common.status')"
          data-field="status"
          data-field-query
        >
          <a-select
            v-model:value="filters.status"
            :options="[
              { label: $t('agent-manager.status.enabled'), value: 'enabled' },
              { label: $t('agent-manager.status.disabled'), value: 'disabled' },
            ]"
            allow-clear
            style="width: 140px"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <div
        v-access:code="'agent-manager:environment:list'"
        class="flex flex-wrap items-center gap-2"
      >
        <ListCreateButton
          v-access:code="'agent-manager:environment:manage'"
          :disabled="isPlatformTenant && !selectedTenantId"
          @click="openEditor()"
        >
          {{ $t('agent-manager.environments.add') }}
        </ListCreateButton>
      </div>
    </template>
    <template #batch>
      <div v-access:code="'agent-manager:environment:list'">
        <TableBatchActions
          allow-status
          allow-delete
          :delete-disabled="!batchSelectedRows.every((record) => !record.isDefault)"
          delete-access-code="agent-manager:environment:manage"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="agent-manager:environment:manage"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        />
      </div>
    </template>
    <div v-access:code="'agent-manager:environment:list'">
      <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />

      <a-table
        :sorting="sorting"
        sort-resource="taskEnvironment"
        :columns="columns"
        :data-source="items"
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
          <template v-if="column.dataIndex === 'name'">
            <div class="flex min-w-0 items-center gap-1 font-medium">
              <span class="min-w-0 truncate" :title="record.name">{{ record.name }}</span>
              <a-tag v-if="record.isDefault" class="shrink-0" color="blue">
                {{ $t('agent-manager.environments.default') }}
              </a-tag>
            </div>
          </template>
          <template v-else-if="column.dataIndex === 'code'">
            <span class="font-mono text-xs" :title="record.code">{{ record.code }}</span>
          </template>

          <template v-else-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'agent-manager:environment:manage'"
              :checked="record.status === 'enabled'"
              :request="(checked: boolean) => changeStatus(record, checked)"
            />
          </template>
          <TableRowActions
            v-else-if="column.key === 'action'"
            :items="[
              {
                key: 'openEditor',
                label: $t('agent-manager.common.edit'),
                access: 'agent-manager:environment:manage',
                run: () => openEditor(record),
              },
              {
                key: 'remove',
                label: $t('agent-manager.common.delete'),
                access: 'agent-manager:environment:manage',
                visible: Boolean(!record.isDefault),
                danger: true,
                run: () => remove(record),
              },
            ]"
          />
        </template>
      </a-table>

      <a-modal
        centered
        v-model:open="editorOpen"
        :confirm-loading="saving"
        :title="
          editing ? $t('agent-manager.environments.edit') : $t('agent-manager.environments.add')
        "
        @ok="save"
      >
        <a-form ref="formRef" layout="vertical" :model="formState">
          <a-form-item
            v-if="isPlatformTenant"
            :label="$t('agent-manager.common.tenant')"
            name="tenantId"
            :rules="[{ required: true, message: $t('agent-manager.environments.selectTenant') }]"
          >
            <a-select
              option-filter-prop="label"
              v-model:value="formState.tenantId"
              :disabled="Boolean(editing)"
              :options="
                tenantOptions.map((item) => ({
                  label: `${item.name} (${item.id})`,
                  value: item.id,
                }))
              "
              :placeholder="$t('agent-manager.environments.selectTenant')"
              show-search
            />
          </a-form-item>
          <a-form-item
            :label="$t('agent-manager.environments.code')"
            name="code"
            :rules="[{ required: true, pattern: /^[a-z0-9][a-z0-9_-]{0,63}$/ }]"
          >
            <a-input v-model:value="formState.code" :disabled="Boolean(editing)" />
          </a-form-item>
          <a-form-item
            :label="$t('agent-manager.environments.name')"
            name="name"
            :rules="[{ required: true }]"
          >
            <a-input v-model:value="formState.name" :maxlength="128" />
          </a-form-item>
          <a-form-item
            :label="$t('agent-manager.environments.descriptionField')"
            data-field="description"
          >
            <a-textarea v-model:value="formState.description" :maxlength="2000" :rows="3" />
          </a-form-item>
          <a-form-item :label="$t('agent-manager.common.status')" data-field="enabled">
            <a-switch v-model:checked="formState.enabled" />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
