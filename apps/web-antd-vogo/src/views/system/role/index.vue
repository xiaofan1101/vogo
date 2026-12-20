<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { RoleApi } from '#/api/system/role';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import { deleteRoleApi, getRoleListApi, setRoleStatusApi } from '#/api/system/role';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';
import { createManualOrderColumn } from '#/utils/manual-order-column';
import { StepUpInterrupted } from '#/utils/response-error-code';

import RoleEdit from './edit.vue';
import RoleMembers from './members.vue';

defineOptions({ name: 'RoleManagement' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('role', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'code', label: $t('listFilter.code') },
  {
    key: 'dataScope',
    label: $t('listFilter.dataScope'),
    kind: 'select',
    options: [1, 2, 3, 4].map((value) => ({ label: dataScopeLabel(value), value })),
  },
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const dataSource = ref<RoleApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<RoleApi.Item | undefined>();
const copySource = ref<RoleApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: '',
  status: undefined as number | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('system.texts.roleName'),
    width: 240,
  },
  { dataIndex: 'code', ellipsis: true, title: $t('system.texts.roleCode'), width: 180 },
  { dataIndex: 'dataScope', title: $t('system.texts.dataScope'), width: 150 },
  { dataIndex: 'validFrom', title: $t('listFilter.fields.validFrom'), width: LIST_WIDTH.dateTime },
  {
    dataIndex: 'validUntil',
    title: $t('listFilter.fields.validUntil'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  createManualOrderColumn(),
  ...createAuditColumns(),
  createActionColumn('more'),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<RoleApi.Item>({
  deleteRequest: deleteRoleApi,
  getCheckboxProps: (record) => ({ disabled: record.isBuiltin }),
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setRoleStatusApi(ids, enabled ? 1 : 2),
});

function dataScopeLabel(scope: number) {
  const labels: Record<number, string> = {
    1: $t('system.texts.allData'),
    2: $t('system.texts.thisDepartment'),
    3: $t('system.texts.thisDepartmentAndItsSubdepartments'),
    4: $t('system.texts.selfOnly'),
  };
  return labels[scope] || $t('system.texts.unknown');
}

function handleDataViewChange() {
  sorting.reset(true);
  listExport.value = undefined;
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      name: applied.value.searchForm.name || undefined,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.searchForm.status,
    };
    const data = await getRoleListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('role', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

function handleTableChange(pag: TablePaginationConfig) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

const {
  sorting,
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
  sorting.reset();
  resetListFilters(extraFilters);
  searchForm.name = '';
  searchForm.status = undefined;
  handleSearch();
}

function handleAdd() {
  editRecord.value = undefined;
  copySource.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: RoleApi.Item) {
  editRecord.value = record;
  copySource.value = undefined;
  editOpen.value = true;
}

function handleCopy(record: RoleApi.Item) {
  editRecord.value = undefined;
  copySource.value = record;
  editOpen.value = true;
}

const membersOpen = ref(false);
const membersRole = ref<RoleApi.Item | undefined>();
function handleMembers(record: RoleApi.Item) {
  membersRole.value = record;
  membersOpen.value = true;
}

function handleDelete(record: RoleApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteRoleArg0', { arg0: record.name }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      try {
        await deleteRoleApi([record.id]);
        // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
        clearBatchSelection();
        message.success($t('system.texts.operationSuccessful'));
        await loadData();
      } catch (error) {
        if (!(error instanceof StepUpInterrupted)) throw error;
      }
    },
  });
}

async function handleStatusChange(record: RoleApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setRoleStatusApi([record.id], status);
    message.success($t('system.texts.operationSuccessful'));
    await loadData();
  } catch {
    // Restore the previous status.
  }
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});

useFieldAccess('system:role');
</script>

<template>
  <RoleEdit
    v-model:open="editOpen"
    :copy-from="copySource"
    :record="editRecord"
    @success="handleSuccess"
  />
  <BusinessDataView
    :list-export="listExport"
    :title="$t('system.texts.roleManagement')"
    resource="system:role"
    :fields="[
      { key: 'name', title: $t('system.texts.roleName') },
      { key: 'code', title: $t('system.texts.roleCode') },
    ]"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('system.texts.roleName')" data-field="name" data-field-query>
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="$t('system.texts.enterARoleName')"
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
      <ListCreateButton v-access:code="'system:role:add'" @click="handleAdd">
        {{ $t('system.texts.addRole') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="system:role:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="system:role:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="role"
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
            v-access:code="'system:role:edit'"
            :checked="record.status === 1"
            :disabled="record.isBuiltin"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>
        <template v-if="column.dataIndex === 'name'">
          <div class="flex min-w-0 items-center gap-2">
            <span class="min-w-0 truncate" :title="record.name">{{ record.name }}</span>
            <a-tag
              v-if="record.isBuiltin"
              class="!me-0 max-w-[50%] shrink-0 truncate"
              :title="$t('system.texts.builtInRole')"
              color="blue"
            >
              {{ $t('system.texts.builtInRole') }}
            </a-tag>
          </div>
        </template>
        <template v-if="column.dataIndex === 'dataScope'">
          <a-tag>{{ dataScopeLabel(record.dataScope) }}</a-tag>
        </template>
        <template v-if="column.dataIndex === 'validFrom'">
          {{ formatDateTime(record.validFrom) || $t('system.texts.unlimited') }}
        </template>
        <template v-if="column.dataIndex === 'validUntil'">
          {{ formatDateTime(record.validUntil) || $t('system.texts.permanent') }}
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'handleMembers',
              label: $t('system.texts.members'),
              access: 'system:user:list',
              run: () => handleMembers(record),
            },
            {
              key: 'handleEdit',
              label: $t('system.texts.edit'),
              access: 'system:role:edit',
              run: () => handleEdit(record),
            },
            {
              key: 'handleCopy',
              label: $t('system.texts.copy'),
              access: 'system:role:add',
              visible: Boolean(record.code !== 'superadmin'),
              run: () => handleCopy(record),
            },
            {
              key: 'handleDelete',
              label: $t('system.texts.delete'),
              access: 'system:role:delete',
              visible: Boolean(!record.isBuiltin),
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>
    <RoleMembers v-model:open="membersOpen" :role="membersRole" />
  </BusinessDataView>
</template>
