<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MemberApi } from '#/api/member/member';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  createMemberLevelApi,
  deleteMemberLevelApi,
  getMemberLevelListApi,
  setMemberLevelStatusApi,
  updateMemberLevelApi,
} from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useDictOptions } from '#/composables/use-dict-options';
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

defineOptions({ name: 'TenantMemberLevel' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberLevel', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const searchForm = reactive({ keyword: '', status: undefined as number | undefined });
const statusOptions = useDictOptions(() => 'sys_common_status');
const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<MemberApi.LevelItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const form = reactive<MemberApi.LevelEditParams>({
  code: '',
  discount: 1,
  name: '',
  pointsMin: 0,
  status: 1,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('member.level.name'),
    width: 200,
  },
  { dataIndex: 'code', ellipsis: true, title: $t('member.level.code'), width: 140 },
  {
    align: 'right' as const,
    dataIndex: 'pointsMin',
    title: $t('member.level.minPoints'),
    width: 130,
  },
  {
    align: 'right' as const,
    dataIndex: 'discount',
    title: $t('member.level.discount'),
    width: 100,
  },
  { dataIndex: 'status', title: $t('member.common.status'), width: LIST_WIDTH.status },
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
} = useTableBatchSelection<MemberApi.LevelItem>({
  deleteRequest: deleteMemberLevelApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setMemberLevelStatusApi(ids, enabled ? 1 : 2),
});

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...applied.value.searchForm,
      ...buildListFilterParams(applied.value.extraFilters),
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getMemberLevelListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('member_level', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

async function handleStatusChange(record: MemberApi.LevelItem, checked: boolean) {
  await setMemberLevelStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('member.common.operationSuccess'));
}

function resetForm() {
  Object.assign(form, {
    code: '',
    discount: 1,
    id: undefined,
    name: '',
    pointsMin: 0,
    remark: '',
    status: 1,
  });
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: MemberApi.LevelItem) {
  Object.assign(form, record);
  editOpen.value = true;
}

async function handleSave() {
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = form;
    await (recordId
      ? updateMemberLevelApi({ ...writeFields, id: recordId })
      : createMemberLevelApi(writeFields));
    message.success($t('member.common.operationSuccess'));
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: MemberApi.LevelItem) {
  Modal.confirm({
    content: $t('member.level.deleteConfirm', { name: record.name }),
    title: $t('member.list.confirmDelete'),
    async onOk() {
      await deleteMemberLevelApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('member.common.operationSuccess'));
      await loadData();
    },
  });
}

function handleTableChange(pag: TablePaginationConfig) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

onMounted(loadData);

function handleDataViewChange() {
  sorting.reset(true);
  listExport.value = undefined;
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}
const initialListSearch = { ...searchForm };
const {
  sorting,
  applied,
  refresh,
  search: handleListSearch,
} = useListQuery({
  filters: () => ({ searchForm, extraFilters }),
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});
function handleListReset() {
  sorting.reset();
  resetListFilters(extraFilters);
  Object.assign(searchForm, initialListSearch);
  handleListSearch();
}

useFieldAccess('member:level');
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('member.level.title')"
    resource="member:level"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('listFilter.keyword')" data-field="keyword" data-field-query>
          <a-input v-model:value="searchForm.keyword" allow-clear />
        </a-form-item>
        <a-form-item :label="$t('listFilter.status')" data-field="status" data-field-query>
          <DictSelect
            v-model:value="searchForm.status"
            allow-clear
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
      <ListCreateButton @click="handleAdd">{{ $t('member.level.add') }}</ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="member:level:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="member:level:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="memberLevel"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
      }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'member:level:edit'"
            :checked="record.status === 1"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            { key: 'handleEdit', label: $t('member.common.edit'), run: () => handleEdit(record) },
            {
              key: 'handleDelete',
              label: $t('member.common.delete'),
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>

    <a-modal
      centered
      v-model:open="editOpen"
      :confirm-loading="saving"
      :title="$t('member.level.title')"
      @ok="handleSave"
    >
      <a-form :model="form" layout="vertical">
        <a-form-item :label="$t('member.level.name')" required data-field="name">
          <a-input v-model:value="form.name" />
        </a-form-item>
        <a-form-item :label="$t('member.level.code')" required data-field="code">
          <a-input v-model:value="form.code" />
        </a-form-item>
        <a-form-item :label="$t('member.level.minPoints')" data-field="pointsMin">
          <a-input-number v-model:value="form.pointsMin" class="w-full" :min="0" />
        </a-form-item>
        <a-form-item :label="$t('member.level.discount')" data-field="discount">
          <a-input-number
            v-model:value="form.discount"
            class="w-full"
            :min="0"
            :max="1"
            :step="0.01"
          />
        </a-form-item>
        <a-form-item :label="$t('member.common.status')" data-field="status">
          <a-radio-group v-model:value="form.status">
            <a-radio v-for="item in statusOptions" :key="item.value" :value="Number(item.value)">
              {{ item.label }}
            </a-radio>
          </a-radio-group>
        </a-form-item>
      </a-form>
    </a-modal>
  </BusinessDataView>
</template>
