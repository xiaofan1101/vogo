<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { DictItemListFlags } from './dict-permissions';

import type { DictDataApi } from '#/api/system/dict-data';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref, watch } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteDictDataApi,
  getDictDataListApi,
  setDictDataStatusApi,
} from '#/api/system/dict-data';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { provideTableExport } from '#/components/resizable-table/table-export';
import TableExportButton from '#/components/resizable-table/table-export-button.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { invalidateDictOptions } from '#/composables/use-dict-options';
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

import DictDataEdit from './data-edit.vue';
import { dictItemActions } from './dict-permissions';
import { isPlatformDictType } from './dict-type-code';

defineOptions({ name: 'DictData' });
const props = defineProps<{
  dictType: string;
}>();
const { listExport, setListExport } = useListExport();
const tableExport = provideTableExport();
// 抽屉里的字典项按字典项资源判断字段权限，不能沿用外层字典页的资源。
useFieldAccess('system:dict-data');
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('dictData', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'value', label: $t('listFilter.value') },
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const open = defineModel<boolean>('open', { default: false });

const loading = ref(false);
const dataSource = ref<DictDataApi.Item[]>([]);
// 列表接口告知所属字典是否内置、是否继承自平台，决定可以做哪些操作。
const listFlags = ref<DictItemListFlags>({});
const actions = computed(() => dictItemActions(listFlags.value));
const editOpen = ref(false);
const editRecord = ref<DictDataApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  label: '',
  status: undefined as number | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'label',
    ellipsis: true,
    title: $t('system.texts.dictionaryLabel'),
    width: 160,
  },
  { dataIndex: 'value', ellipsis: true, title: $t('system.texts.dictionaryValue'), width: 160 },
  { dataIndex: 'listClass', title: $t('system.texts.displayStyle'), width: 110 },
  { dataIndex: 'isDefault', title: $t('system.texts.defaultStatus'), width: 120 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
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
} = useTableBatchSelection<DictDataApi.Item>({
  deleteRequest: deleteDictDataApi,
  getCheckboxProps: () => ({ disabled: !actions.value.delete }),
  onSuccess: () => {
    invalidateDictOptions();
    return loadData();
  },
  statusRequest: (ids, enabled) => setDictDataStatusApi(ids, enabled ? 1 : 2),
});

async function loadData() {
  if (!props.dictType) return;
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      dictType: props.dictType,
      label: applied.value.searchForm.label || undefined,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.searchForm.status,
    };
    const data = await getDictDataListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('dict_data', listParams, data, ['dictType']);

    dataSource.value = data.items;
    pagination.total = data.total;
    listFlags.value = { builtin: data.builtin, inherited: data.inherited };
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
  searchForm.label = '';
  searchForm.status = undefined;
  handleSearch();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: DictDataApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: DictDataApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteDictionaryEntryArg0', { arg0: record.label }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteDictDataApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      invalidateDictOptions();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: DictDataApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setDictDataStatusApi([record.id], status);
    invalidateDictOptions();
    record.status = status;
    message.success($t('system.texts.operationSuccessful'));
  } catch {
    // Restore the previous status.
  }
}

function handleSuccess() {
  loadData();
}

// 抽屉在字典之间复用，打开时清掉上一个字典的勾选和筛选。
watch([open, () => props.dictType], ([val]) => {
  sorting.reset(true);
  listExport.value = undefined;
  loading.value = false;
  if (val) {
    clearBatchSelection();
    resetListFilters(extraFilters);
    pagination.current = 1;
    searchForm.label = '';
    searchForm.status = undefined;
    handleSearch();
  }
});

onMounted(() => {
  if (open.value) {
    loadData();
  }
});
</script>

<template>
  <a-drawer
    v-model:open="open"
    :title="$t('system.texts.dictionaryEntriesArg0', { arg0: dictType })"
    placement="right"
    width="min(1100px, 96vw)"
  >
    <div class="mb-4">
      <h1 class="text-lg font-medium">{{ $t('system.texts.dictionaryEntryList') }}</h1>
    </div>
    <ListPageToolbar class="mb-4">
      <template #search>
        <a-form class="dict-data-search" layout="inline" @submit.prevent="handleSearch">
          <a-form-item class="dict-data-search__label" :label="$t('system.texts.dictionaryLabel')">
            <a-input
              v-model:value="searchForm.label"
              allow-clear
              :placeholder="$t('system.texts.enterADictionaryLabel')"
            />
          </a-form-item>
          <a-form-item :label="$t('system.texts.status')">
            <DictSelect
              v-model:value="searchForm.status"
              allow-clear
              class="dict-data-status-select"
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
      <template #actions>
        <TableExportButton v-if="listExport" :list-export="listExport" :registry="tableExport" />
        <ListCreateButton
          v-if="actions.add"
          v-access:code="'system:dict-data:add'"
          @click="handleAdd"
        >
          {{ $t('system.texts.addEntry') }}
        </ListCreateButton>
      </template>
      <template #batch>
        <TableBatchActions
          allow-delete
          allow-status
          delete-access-code="system:dict-data:delete"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="system:dict-data:edit"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        />
      </template>
    </ListPageToolbar>

    <a-table
      :sorting="sorting"
      sort-resource="dictData"
      class="dict-data-table"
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
      :scroll="{ x: 'max-content' }"
      row-key="id"
      size="middle"
      table-layout="fixed"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'listClass'">
          <a-tag v-if="record.listClass" :color="record.listClass">{{ record.listClass }}</a-tag>
          <span v-else>-</span>
        </template>
        <template v-if="column.dataIndex === 'isDefault'">
          <a-tag :color="record.isDefault ? 'green' : ''">
            {{ record.isDefault ? $t('system.texts.yes') : $t('system.texts.no') }}
          </a-tag>
        </template>
        <template v-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'system:dict-data:edit'"
            :checked="record.status === 1"
            :disabled="!actions.toggle"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'handleEdit',
              label: $t('system.texts.edit'),
              access: 'system:dict-data:edit',
              visible: Boolean(actions.edit),
              run: () => handleEdit(record),
            },
            {
              key: 'handleDelete',
              label: $t('system.texts.delete'),
              access: 'system:dict-data:delete',
              visible: Boolean(actions.delete),
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>

    <a-alert
      v-if="listFlags.inherited"
      class="mb-3"
      :message="
        $t(
          isPlatformDictType(dictType)
            ? 'system.texts.inheritedReservedDictionaryReadonly'
            : 'system.texts.inheritedDictionaryReadonly',
        )
      "
      show-icon
      type="info"
    />
    <DictDataEdit
      v-model:open="editOpen"
      :dict-type="dictType"
      :value-locked="!actions.editValue"
      :record="editRecord"
      @success="handleSuccess"
    />
  </a-drawer>
</template>

<style scoped>
.dict-data-search {
  margin-bottom: 8px;
}

.dict-data-search__label :deep(.ant-input) {
  width: 260px;
}

.dict-data-status-select {
  width: 120px;
}

.dict-data-table :deep(.ant-table-thead > tr > th) {
  white-space: nowrap;
}

@media (max-width: 640px) {
  .dict-data-search :deep(.ant-form-item) {
    display: flex;
    width: 100%;
    margin-inline-end: 0;
  }

  .dict-data-search :deep(.ant-form-item-control) {
    flex: 1;
    min-width: 0;
  }

  .dict-data-search__label :deep(.ant-input),
  .dict-data-status-select {
    width: 100%;
  }
}
</style>
