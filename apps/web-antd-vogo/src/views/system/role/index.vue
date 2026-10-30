<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { deleteRoleApi, getRoleListApi, type RoleApi, setRoleStatusApi } from '#/api/system/role';
import BusinessDataView from '#/components/business-data-view.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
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

import RoleEdit from './edit.vue';
import RoleMembers from './members.vue';

defineOptions({ name: 'RoleManagement' });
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
  { dataIndex: 'name', title: $t('system.texts.roleName'), width: 200 },
  { dataIndex: 'code', title: $t('system.texts.roleCode'), width: 180 },
  { dataIndex: 'dataScope', title: $t('system.texts.dataScope'), width: 150 },
  { ellipsis: true, key: 'validity', title: $t('system.texts.roleValidity'), width: 220 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 100 },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 160 },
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

function formatValidity(record: RoleApi.Item) {
  if (!record.validFrom && !record.validUntil) {
    return $t('system.texts.permanent');
  }
  return $t('system.texts.arg0ToArg1', {
    arg0: record.validFrom || $t('system.texts.unlimited'),
    arg1: record.validUntil || $t('system.texts.unlimited'),
  });
}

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
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getRoleListApi({
      ...buildListFilterParams(extraFilters),
      name: searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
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

function handleSearch() {
  clearBatchSelection();
  pagination.current = 1;
  loadData();
}

function handleReset() {
  resetListFilters(extraFilters);
  searchForm.name = '';
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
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
      await deleteRoleApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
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
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
          >
            <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
            <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            v-model="extraFilters"
            :fields="completeFilterFields"
            @search="handleSearch"
          />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">
            {{ $t('system.texts.search2') }}
          </a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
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
      <a-button v-access:code="'system:role:add'" type="primary" @click="handleAdd">
        {{ $t('system.texts.addRole') }}
      </a-button>
    </template>
    <div class="px-5 pb-5">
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
          showTotal: (total: number) => $t('system.texts.arg0Items', { arg0: total }),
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
            <a-space>
              <span>{{ record.name }}</span>
              <a-tag v-if="record.isBuiltin" color="blue">
                {{ $t('system.texts.builtInRole') }}
              </a-tag>
            </a-space>
          </template>
          <template v-if="column.dataIndex === 'dataScope'">
            <a-tag>{{ dataScopeLabel(record.dataScope) }}</a-tag>
          </template>
          <template v-if="column.key === 'validity'">
            <span>{{ formatValidity(record) }}</span>
          </template>
          <template v-if="column.key === 'action'">
            <a-button
              v-access:code="'system:user:list'"
              size="small"
              type="link"
              @click="handleMembers(record)"
            >
              {{ $t('system.texts.members') }}
            </a-button>
            <a-button
              v-access:code="'system:role:edit'"
              size="small"
              type="link"
              @click="handleEdit(record)"
            >
              {{ $t('system.texts.edit') }}
            </a-button>
            <!-- 超级管理员的权限来自全部菜单而非勾选，复制出来没有意义。 -->
            <a-button
              v-access:code="'system:role:add'"
              v-if="record.code !== 'superadmin'"
              size="small"
              type="link"
              @click="handleCopy(record)"
            >
              {{ $t('system.texts.copy') }}
            </a-button>
            <a-button
              v-access:code="'system:role:delete'"
              v-if="!record.isBuiltin"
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
    </div>
    <RoleMembers v-model:open="membersOpen" :role="membersRole" />
  </BusinessDataView>
</template>
