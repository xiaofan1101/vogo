<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteDictTypeApi,
  type DictTypeApi,
  exportDictTypesApi,
  getDictTypeListApi,
  importDictTypesApi,
  setDictTypeStatusApi,
} from '#/api/system/dict-type';
import BusinessDataView from '#/components/business-data-view.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { invalidateDictOptions } from '#/composables/use-dict-options';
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

import DictData from './data.vue';
import { dictTypeActions } from './dict-permissions';
import { dictTransferFileName, downloadJson, parseDictTransfer } from './dict-transfer';
import { isPlatformDictType } from './dict-type-code';
import DictTypeEdit from './edit.vue';

defineOptions({ name: 'DictManagement' });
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
// 当前列表里可以覆盖的平台字典，新建同编码字典时提示将覆盖；平台前缀的字典不能覆盖。
const platformTypes = computed(() =>
  dataSource.value
    .filter((item) => item.inherited && !isPlatformDictType(item.type))
    .map((item) => ({ name: item.name, type: item.type })),
);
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
  { dataIndex: 'name', title: $t('system.texts.dictionaryName'), width: 220 },
  { dataIndex: 'type', title: $t('system.texts.dictionaryType'), width: 220 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 100 },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 280 },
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
  try {
    const data = await getDictTypeListApi({
      ...buildListFilterParams(extraFilters),
      name: searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      type: searchForm.type || undefined,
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
  searchForm.type = '';
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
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
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('system:dict-type');
</script>

<template>
  <BusinessDataView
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
        delete-access-code="system:dict-type:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="system:dict-type:status"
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
      <a-button v-access:code="'system:dict-type:add'" type="primary" @click="handleAdd">
        {{ $t('system.texts.addDictionaryType') }}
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
          <template v-if="column.dataIndex === 'name'">
            {{ record.name }}
            <a-tag v-if="record.isBuiltin" class="ml-1">
              {{ $t('system.texts.builtinDictionary') }}
            </a-tag>
            <a-tag v-if="record.inherited" class="ml-1" color="blue">
              {{ $t('system.texts.platformDictionary') }}
            </a-tag>
          </template>
          <template v-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'system:dict-type:status'"
              :checked="record.status === 1"
              :disabled="!dictTypeActions(record).toggle"
              :request="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleDictData(record)">
              {{ $t('system.texts.dictionaryEntries') }}
            </a-button>
            <a-button
              v-if="dictTypeActions(record).edit"
              v-access:code="'system:dict-type:edit'"
              size="small"
              type="link"
              @click="handleEdit(record)"
            >
              {{ $t('system.texts.edit') }}
            </a-button>
            <a-button
              v-if="dictTypeActions(record).export"
              v-access:code="'system:dict-type:export'"
              size="small"
              type="link"
              @click="handleExport([record.id])"
            >
              {{ $t('system.texts.export') }}
            </a-button>
            <a-button
              v-if="dictTypeActions(record).delete"
              v-access:code="'system:dict-type:delete'"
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

      <DictTypeEdit
        v-model:open="editOpen"
        :platform-types="platformTypes"
        :record="editRecord"
        @success="handleSuccess"
      />
      <DictData v-model:open="dataOpen" :dict-type="currentDictType" />
    </div>
  </BusinessDataView>
</template>
