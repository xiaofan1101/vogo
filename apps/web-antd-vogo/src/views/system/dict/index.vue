<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { DictTypeApi } from '#/api/system/dict-type';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteDictTypeApi,
  exportDictTypesApi,
  getDictTypeListApi,
  importDictTypesApi,
  setDictTypeStatusApi,
} from '#/api/system/dict-type';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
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

import DictData from './data.vue';
import { dictTypeActions } from './dict-permissions';
import { dictTransferFileName, downloadJson, parseDictTransfer } from './dict-transfer';
import DictTypeEdit from './edit.vue';

defineOptions({ name: 'DictManagement' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('dictType', extraFilterFields.value),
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
const dataSource = ref<DictTypeApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<DictTypeApi.Item | undefined>();
const dataOpen = ref(false);
const currentDictType = ref('');
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: '',
  type: '',
  status: undefined as number | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('system.texts.dictionaryName'),
    width: LIST_WIDTH.name,
  },
  { dataIndex: 'type', ellipsis: true, title: $t('system.texts.dictionaryType'), width: 220 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn('more'),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedIds: batchSelectedIds,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<DictTypeApi.Item>({
  deleteRequest: deleteDictTypeApi,
  getCheckboxProps: (record) => ({ disabled: !dictTypeActions(record).toggle }),
  onSuccess: () => {
    invalidateDictOptions();
    return loadData();
  },
  statusRequest: (ids, enabled) => setDictTypeStatusApi(ids, enabled ? 1 : 2),
});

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
      type: applied.value.searchForm.type || undefined,
    };
    const data = await getDictTypeListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('dict_type', listParams, data);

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
  searchForm.type = '';
  searchForm.status = undefined;
  handleSearch();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: DictTypeApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: DictTypeApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteDictionaryTypeArg0', { arg0: record.name }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteDictTypeApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      invalidateDictOptions();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: DictTypeApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setDictTypeStatusApi([record.id], status);
    invalidateDictOptions();
    record.status = status;
    message.success($t('system.texts.operationSuccessful'));
  } catch {
    // Restore the previous status.
  }
}

function handleDictData(record: DictTypeApi.Item) {
  currentDictType.value = record.type;
  dataOpen.value = true;
}

const exporting = ref(false);
const importing = ref(false);

async function handleExport(ids: string[]) {
  exporting.value = true;
  try {
    downloadJson(dictTransferFileName(), await exportDictTypesApi(ids));
  } finally {
    exporting.value = false;
  }
}

// 导入按编码更新已有字典、按值更新已有字典项，文件里没有的字典项保留。
async function handleImport(file: File) {
  importing.value = true;
  try {
    const result = await importDictTypesApi(parseDictTransfer(await file.text()));
    message.success(
      $t('system.texts.dictImportedArg0Arg1', { arg0: result.types, arg1: result.items }),
    );
    invalidateDictOptions();
    await loadData();
  } catch (error) {
    if (error instanceof Error && !('response' in error)) message.error(error.message);
  } finally {
    importing.value = false;
  }
  return false;
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});

function handleDataViewChange() {
  sorting.reset(true);
  listExport.value = undefined;
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('system:dict-type');
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('system.texts.dictionaryManagement')"
    resource="system:dict-type"
    :resources="['system:dict-type', 'system:dict-data']"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('system.texts.dictionaryName')" data-field="name" data-field-query>
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="$t('system.texts.enterADictionaryName')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.dictionaryType')" data-field="type" data-field-query>
          <a-input
            v-model:value="searchForm.type"
            allow-clear
            :placeholder="$t('system.texts.enterADictionaryType')"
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
      <a-upload
        accept=".json,application/json"
        :before-upload="handleImport"
        :disabled="importing"
        :show-upload-list="false"
      >
        <a-button v-access:code="'system:dict-type:import'" :loading="importing">
          {{ $t('system.texts.import') }}
        </a-button>
      </a-upload>
      <ListCreateButton v-access:code="'system:dict-type:add'" @click="handleAdd">
        {{ $t('system.texts.addDictionaryType') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="system:dict-type:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="system:dict-type:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />

      <a-button
        v-access:code="'system:dict-type:export'"
        :disabled="batchSelectedIds.length === 0"
        :loading="exporting"
        @click="handleExport(batchSelectedIds)"
      >
        {{ $t('system.texts.exportSelected') }}
      </a-button>
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="dictType"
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
        <template v-if="column.dataIndex === 'name'">
          <div class="flex min-w-0 items-center gap-1">
            <span class="min-w-0 truncate" :title="record.name">{{ record.name }}</span>
            <a-tag
              v-if="record.isBuiltin"
              class="!me-0 max-w-[32%] shrink-0 truncate"
              :title="$t('system.texts.builtinDictionary')"
            >
              {{ $t('system.texts.builtinDictionary') }}
            </a-tag>
            <a-tag
              v-if="record.inherited"
              class="!me-0 max-w-[32%] shrink-0 truncate"
              :title="$t('system.texts.platformDictionary')"
              color="blue"
            >
              {{ $t('system.texts.platformDictionary') }}
            </a-tag>
          </div>
        </template>
        <template v-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'system:dict-type:edit'"
            :checked="record.status === 1"
            :disabled="!dictTypeActions(record).toggle"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'handleDictData',
              label: $t('system.texts.dictionaryEntries'),
              run: () => handleDictData(record),
            },
            {
              key: 'handleEdit',
              label: $t('system.texts.edit'),
              access: 'system:dict-type:edit',
              visible: Boolean(dictTypeActions(record).edit),
              run: () => handleEdit(record),
            },
            {
              key: 'handleExport',
              label: $t('system.texts.export'),
              access: 'system:dict-type:export',
              visible: Boolean(dictTypeActions(record).export),
              run: () => handleExport([record.id]),
            },
            {
              key: 'handleDelete',
              label: $t('system.texts.delete'),
              access: 'system:dict-type:delete',
              visible: Boolean(dictTypeActions(record).delete),
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>

    <DictTypeEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    <DictData v-model:open="dataOpen" :dict-type="currentDictType" />
  </BusinessDataView>
</template>
