<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MemberApi } from '#/api/member/member';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  createMemberGroupApi,
  deleteMemberGroupApi,
  getMemberGroupListApi,
  getMemberMenuListApi,
  setMemberGroupStatusApi,
  updateMemberGroupApi,
} from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import ManualOrderInput from '#/components/manual-order-input.vue';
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

defineOptions({ name: 'TenantMemberGroup' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberGroup', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const rows = ref<MemberApi.GroupItem[]>([]);
const menus = ref<MemberApi.MenuItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const search = reactive({ keyword: '', status: undefined as number | undefined });
const form = reactive({
  code: '',
  id: undefined as string | undefined,
  menuIds: [] as string[],
  name: '',
  remark: '',
  sort: undefined as number | undefined,
  status: 1,
});
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('operations.member.groupName'),
    width: 200,
  },
  { dataIndex: 'code', ellipsis: true, title: $t('operations.common.code'), width: 160 },
  { dataIndex: 'menuIds', title: $t('operations.member.menuPermissions'), width: 260 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
  createManualOrderColumn(),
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
} = useTableBatchSelection<MemberApi.GroupItem>({
  deleteRequest: deleteMemberGroupApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setMemberGroupStatusApi(ids, enabled ? 1 : 2),
});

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
      ...applied.value.search,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const [groupData, menuData] = await Promise.all([
      getMemberGroupListApi(listParams),
      getMemberMenuListApi(),
    ]);

    if (!sortRequest.accept()) return;
    setListExport('member_group', listParams, groupData);
    rows.value = groupData.items;
    pagination.total = groupData.total;
    menus.value = menuData.items;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

async function changeStatus(record: MemberApi.GroupItem, checked: boolean) {
  await setMemberGroupStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('operations.common.operationSuccess'));
}

function edit(record?: MemberApi.GroupItem) {
  Object.assign(
    form,
    record
      ? { ...record, menuIds: [...record.menuIds] }
      : {
          code: '',
          id: undefined,
          menuIds: [],
          name: '',
          remark: '',
          sort: undefined as number | undefined,
          status: 1,
        },
  );
  open.value = true;
}

async function save() {
  if (!form.name.trim() || !form.code.trim()) {
    message.warning($t('operations.common.completeRequired'));
    return;
  }
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = form;
    await (recordId
      ? updateMemberGroupApi({ ...writeFields, id: recordId })
      : createMemberGroupApi(writeFields));
    message.success($t('operations.common.operationSuccess'));
    open.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function remove(record: MemberApi.GroupItem) {
  Modal.confirm({
    title: $t('operations.common.confirm'),
    content: $t('operations.member.deleteGroupConfirm', { name: record.name }),
    async onOk() {
      await deleteMemberGroupApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      await loadData();
    },
  });
}

onMounted(loadData);
const initialListSearch = { ...search };
const {
  sorting,
  applied,
  refresh,
  search: handleListSearch,
} = useListQuery({
  filters: () => ({ search, extraFilters }),
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});
function handleListReset() {
  sorting.reset();
  resetListFilters(extraFilters);
  Object.assign(search, initialListSearch);
  handleListSearch();
}

useFieldAccess('member:group');
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('operations.member.groupTitle')"
    resource="member:group"
    :fields="[
      { key: 'name', title: $t('operations.member.groupName') },
      { key: 'code', title: $t('operations.common.code') },
    ]"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <template #search>
      <a-form
        v-access:code="'member:group:list'"
        layout="inline"
        @submit.prevent="handleListSearch"
      >
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input v-model:value="search.keyword" allow-clear />
        </a-form-item>
        <a-form-item :label="$t('listFilter.status')">
          <DictSelect
            v-model:value="search.status"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 120px"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            :model-value="extraFilters"
            :fields="completeFilterFields"
            @search="handleListSearch"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleListReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <div v-access:code="'member:group:list'" class="flex flex-wrap items-center gap-2">
        <ListCreateButton v-access:code="'member:group:add'" @click="edit()">
          {{ $t('operations.common.add') }}
        </ListCreateButton>
      </div></template
    >
    <template #batch>
      <div v-access:code="'member:group:list'" class="flex flex-wrap items-center gap-2">
        <TableBatchActions
          allow-delete
          allow-status
          delete-access-code="member:group:delete"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="member:group:edit"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        /></div
    ></template>
    <div v-access:code="'member:group:list'">
      <a-table
        :sorting="sorting"
        sort-resource="memberGroup"
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        :row-selection="batchRowSelection"
        row-key="id"
        @change="
          (page: TablePaginationConfig) => {
            pagination.current = page.current || 1;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'menuIds'">{{ record.menuIds.length }}</template>
          <template v-else-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'member:group:edit'"
              :checked="record.status === 1"
              :request="(checked: boolean) => changeStatus(record, checked)"
            />
          </template>
          <TableRowActions
            v-else-if="column.key === 'action'"
            :items="[
              {
                key: 'edit',
                label: $t('operations.common.edit'),
                access: 'member:group:edit',
                run: () => edit(record),
              },
              {
                key: 'remove',
                label: $t('operations.common.delete'),
                access: 'member:group:delete',
                danger: true,
                run: () => remove(record),
              },
            ]"
          />
        </template>
      </a-table>

      <FormDrawer
        v-model:open="open"
        :confirm-loading="saving"
        :title="form.id ? $t('operations.member.editGroup') : $t('operations.member.addGroup')"
        @ok="save"
        icon="lucide:users"
      >
        <a-form layout="vertical" :model="form">
          <FormSection>
            <a-form-item :label="$t('operations.member.groupName')" required data-field="name">
              <a-input v-model:value="form.name" />
            </a-form-item>
            <a-form-item :label="$t('operations.common.code')" required data-field="code">
              <a-input v-model:value="form.code" />
            </a-form-item>
            <a-form-item
              class="field-wide"
              :label="$t('operations.member.menuPermissions')"
              data-field="menuIds"
            >
              <a-select v-model:value="form.menuIds" mode="multiple" option-filter-prop="label">
                <a-select-option
                  v-for="menu in menus"
                  :key="menu.id"
                  :label="menu.name"
                  :value="menu.id"
                >
                  {{ menu.name }}
                </a-select-option>
              </a-select>
            </a-form-item>

            <a-form-item :label="$t('operations.common.status')" data-field="status">
              <DictSelect
                v-model:value="form.status"
                type="sys_common_status"
                value-type="number"
              />
            </a-form-item>
            <a-form-item
              class="field-wide"
              :label="$t('operations.common.remark')"
              data-field="remark"
            >
              <a-textarea v-model:value="form.remark" :rows="3" />
            </a-form-item>
            <ManualOrderInput v-model:value="form.sort" />
          </FormSection>
        </a-form>
      </FormDrawer>
    </div>
  </BusinessDataView>
</template>
