<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { GenApi } from '#/api/dev/gen';

import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { message, Modal } from 'ant-design-vue';

import {
  deleteGenCodesApi,
  editGenCodesApi,
  getGenCodesListApi,
  getGenSelectsApi,
  getGenTableListApi,
} from '#/api/dev/gen';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'CodeGenerator' });

const router = useRouter();

// Select options
const selects = ref<GenApi.SelectsData>({
  genTypes: [],
  formModes: [],
  formRoles: [],
  queryWheres: [],
  tableAligns: [],
  dictTypes: [],
  refTables: [],
});

// List state
const loading = ref(false);
const dataSource = ref<GenApi.CodesItem[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive<GenApi.ListParams>({
  genType: undefined,
  varName: undefined,
  genStatus: undefined,
});

const columns = computed(() => [
  { fixed: 'left' as const, dataIndex: 'id', title: 'ID', width: LIST_WIDTH.id },
  { dataIndex: 'genType', title: $t('dev.texts.generationType'), width: 130 },
  { dataIndex: 'tableName', ellipsis: true, title: $t('dev.texts.databaseTable2'), width: 220 },
  { dataIndex: 'varName', ellipsis: true, title: $t('dev.texts.entityName'), width: 180 },
  { dataIndex: 'businessName', ellipsis: true, title: $t('dev.texts.generationName'), width: 180 },
  { dataIndex: 'genStatus', title: $t('dev.texts.generationStatus'), width: 140 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('dev.texts.createdAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(2, 170),
]);

/** Load generator records. */
async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const data = await getGenCodesListApi({
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      genType: applied.value.genType,
      varName: applied.value.varName || undefined,
      genStatus: applied.value.genStatus,
    });
    if (!sortRequest.accept()) return;
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<GenApi.CodesItem>({
  deleteRequest: deleteGenCodesApi,
  onSuccess: loadData,
});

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
  filters: () => searchForm,
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function handleReset() {
  sorting.reset();
  searchForm.genType = undefined;
  searchForm.varName = undefined;
  searchForm.genStatus = undefined;
  handleSearch();
}

/** Resolve a generation type label returned by the API. */
function getGenTypeLabel(value: number): string {
  const item = selects.value.genTypes.find((t) => t.value === value);
  return item?.label || String(value);
}

/** Delete one generator record. */
function handleDelete(record: GenApi.CodesItem) {
  Modal.confirm({
    content: $t('dev.texts.deleteTheGenerationConfigurationForArg0', { arg0: record.varName }),
    title: $t('dev.texts.confirmDeletion'),
    async onOk() {
      await deleteGenCodesApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('dev.texts.deletedSuccessfully'));
      await loadData();
    },
  });
}

// Generate-now modal
const createOpen = ref(false);
const createLoading = ref(false);
const dbTables = ref<GenApi.TableItem[]>([]);
const createForm = reactive({
  genType: undefined as number | undefined,
  tableName: '',
  moduleName: '',
  businessName: '',
  varName: '',
});

/** Convert snake_case to PascalCase. */
function snakeToPascal(s: string): string {
  return s
    .split('_')
    .map((p) => p.charAt(0).toUpperCase() + p.slice(1))
    .join('');
}

/** Infer the module name from the table-name prefix. */
function inferModuleName(tableName: string): string {
  const prefixMap: Record<string, string> = {
    sys: 'system',
    gen: 'dev',
  };
  const parts = tableName.split('_');
  const prefix = parts[0];
  if (parts.length > 1 && prefix !== undefined) {
    return prefixMap[prefix] || prefix;
  }
  return '';
}

/** Open the generate-now modal. */
async function openCreateModal() {
  createForm.genType = undefined;
  createForm.tableName = '';
  createForm.moduleName = '';
  createForm.businessName = '';
  createForm.varName = '';
  createOpen.value = true;
  try {
    dbTables.value = await getGenTableListApi();
  } catch {
    // A failed table lookup must not prevent the modal from opening.
  }
}

/** Populate defaults after a database table is selected. */
function handleTableSelect(tableName: string) {
  const table = dbTables.value.find((t) => t.tableName === tableName);
  if (table) {
    createForm.moduleName = inferModuleName(tableName);
    createForm.businessName = table.tableComment;
    createForm.varName = snakeToPascal(tableName);
  }
}

/** Submit the generate-now form. */
async function handleCreateSubmit() {
  if (!createForm.genType) {
    message.warning($t('dev.texts.selectAGenerationType'));
    return;
  }
  if (!createForm.tableName) {
    message.warning($t('dev.texts.selectADatabaseTable'));
    return;
  }
  if (!createForm.moduleName) {
    message.warning($t('dev.texts.enterAModuleName'));
    return;
  }
  if (!createForm.varName) {
    message.warning($t('dev.texts.enterAnEntityName'));
    return;
  }
  createLoading.value = true;
  try {
    const result = await editGenCodesApi({
      genType: createForm.genType,
      tableName: createForm.tableName,
      moduleName: createForm.moduleName,
      businessName: createForm.businessName,
      varName: createForm.varName,
      options: JSON.stringify({
        autoOps: [],
        columnOps: [],
        headOps: [],
        menu: { icon: '', name: createForm.businessName, pid: '0' },
        presetStep: { formGridCols: 2 },
        tree: { styleType: 1, titleColumn: '' },
      }),
    });
    message.success($t('dev.texts.createdSuccessfully'));
    createOpen.value = false;
    router.push(`/dev/gen/config/${result.id}`);
  } finally {
    createLoading.value = false;
  }
}

onMounted(async () => {
  try {
    selects.value = await getGenSelectsApi();
  } catch {
    // A failed option lookup must not prevent the page from loading.
  }
  loadData();
});

function handleDataViewChange() {
  sorting.reset(true);
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('dev:gen');
</script>

<template>
  <BusinessDataView
    :title="$t('dev.texts.codeGeneration')"
    resource="dev:gen"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('dev.texts.generationType')" data-field="genType" data-field-query>
          <a-select
            v-model:value="searchForm.genType"
            :options="selects.genTypes"
            allow-clear
            :placeholder="$t('dev.texts.select')"
            style="width: 160px"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.entityName')" data-field="varName" data-field-query>
          <a-input
            v-model:value="searchForm.varName"
            allow-clear
            :placeholder="$t('dev.texts.enterAnEntityName')"
          />
        </a-form-item>
        <a-form-item
          :label="$t('dev.texts.generationStatus')"
          data-field="genStatus"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.genStatus"
            allow-clear
            :placeholder="$t('dev.texts.select')"
            style="width: 120px"
          >
            <a-select-option :value="-1">{{ $t('dev.texts.all') }}</a-select-option>
            <a-select-option :value="0">{{ $t('dev.texts.notGenerated') }}</a-select-option>
            <a-select-option :value="1">{{ $t('dev.texts.generated') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <a-button @click="router.push('/dev/gen/visual')">
        {{ $t('dev.texts.visualGenerator') }}
      </a-button>
      <ListCreateButton @click="openCreateModal">
        {{ $t('dev.texts.generateNow') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        delete-access-code="dev:gen:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
      />
    </template>
    <!-- Search filters -->

    <!-- Actions and generator records -->

    <a-table
      :sorting="sorting"
      sort-resource="gen"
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
      :scroll="{ x: 1100 }"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <!-- Generation type -->
        <template v-if="column.dataIndex === 'genType'">
          <a-tag color="blue">{{ getGenTypeLabel(record.genType) }}</a-tag>
        </template>
        <!-- Generation status -->
        <template v-else-if="column.dataIndex === 'genStatus'">
          <a-tag :color="record.genStatus === 1 ? 'green' : 'default'">
            {{ record.genStatus === 1 ? $t('dev.texts.generated') : $t('dev.texts.notGenerated') }}
          </a-tag>
        </template>
        <!-- Row actions -->
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'router.push',
              label: $t('dev.texts.generationConfiguration'),
              run: () => router.push(`/dev/gen/config/${record.id}`),
            },
            {
              key: 'handleDelete',
              label: $t('dev.texts.delete'),
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>

    <!-- Generate-now modal -->
    <a-modal
      centered
      v-model:open="createOpen"
      :confirm-loading="createLoading"
      :title="$t('dev.texts.generateNow')"
      @ok="handleCreateSubmit"
    >
      <a-form layout="vertical">
        <a-form-item :label="$t('dev.texts.generationType')" required>
          <a-select
            v-model:value="createForm.genType"
            :options="selects.genTypes"
            :placeholder="$t('dev.texts.selectAGenerationType')"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.databaseTable2')" required>
          <a-select
            v-model:value="createForm.tableName"
            :placeholder="$t('dev.texts.selectADatabaseTable')"
            show-search
            @change="handleTableSelect"
          >
            <a-select-option v-for="t in dbTables" :key="t.tableName" :value="t.tableName">
              {{ t.tableName }} ({{ t.tableComment }})
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('dev.texts.moduleName')" required>
          <a-input
            v-model:value="createForm.moduleName"
            :placeholder="$t('dev.texts.enterAModuleNameSuchAsSystem')"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.businessName')">
          <a-input
            v-model:value="createForm.businessName"
            :placeholder="$t('dev.texts.enterABusinessName')"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.entityName')" required>
          <a-input
            v-model:value="createForm.varName"
            :placeholder="$t('dev.texts.enterAnEntityNameSuchAsSysuser')"
          />
        </a-form-item>
      </a-form>
    </a-modal>
  </BusinessDataView>
</template>
