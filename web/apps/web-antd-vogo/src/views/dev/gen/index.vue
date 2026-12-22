<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { GenApi } from '#/api/dev/gen';

import { computed, onActivated, onDeactivated, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { useTabbarStore } from '@vben/stores';

import { message, Modal } from 'ant-design-vue';

import { deleteGenCodesApi, getGenCodesListApi, getGenSelectsApi } from '#/api/dev/gen';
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
const tabbar = useTabbarStore();

function configurationPath(id: string) {
  return `/dev/gen/config/${id}`;
}

function editConfiguration(id: string) {
  const path = configurationPath(id);
  // 首次保存会保留新增页的标签键，再次打开这条配置时复用该标签。
  const open = tabbar.getTabs.find((tab) => tab.path === path);
  return router.push(open?.fullPath || path);
}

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
  {
    dataIndex: 'tableComment',
    ellipsis: true,
    title: $t('dev.texts.tableDescription'),
    width: 180,
  },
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
async function loadData(): Promise<void> {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const data = await getGenCodesListApi({
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      genType: applied.value.genType,
      varName: applied.value.varName?.trim() || undefined,
      genStatus: applied.value.genStatus,
    });
    if (!sortRequest.current()) return;
    // 删空当前页时，回到剩余记录的最后一页。
    const lastPage = Math.max(1, Math.ceil(data.total / pagination.pageSize));
    if (pagination.current > lastPage) {
      pagination.current = lastPage;
      return loadData();
    }
    if (!sortRequest.accept()) return;
    dataSource.value = data.items;
    pagination.total = data.total;
  } catch {
    // 请求层已提示，刷新失败时不撤销已经完成的删除。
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
  deleteRequest: deleteRecords,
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

async function deleteRecords(ids: string[]) {
  await deleteGenCodesApi(ids);
  dataSource.value = dataSource.value.filter((record) => !ids.includes(record.id));
  // 删除后不能从已打开的标签回到失效的配置，新增草稿和其他配置不受影响。
  const deletedPaths = new Set(ids.map((id) => configurationPath(id)));
  const tabs = tabbar.getTabs.filter((tab) => deletedPaths.has(tab.path));
  for (const tab of tabs) await tabbar.closeTab(tab, router);
}

function handleDelete(record: GenApi.CodesItem) {
  Modal.confirm({
    content: $t(
      'dev.texts.deleteTheGenerationConfigurationForArg0ThisOnlyDeletesTheConfigurationRe',
      { arg0: record.tableName },
    ),
    title: $t('dev.texts.confirmDeletion'),
    async onOk() {
      await deleteRecords([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('dev.texts.deletedSuccessfully'));
      await loadData();
    },
  });
}

// 列表开启标签页缓存时，返回后也要显示新保存的配置和最新生成状态。
let wasInactive = false;
onDeactivated(() => {
  wasInactive = true;
});
onActivated(() => {
  if (wasInactive) {
    wasInactive = false;
    void refresh();
  }
});

onMounted(async () => {
  try {
    selects.value = await getGenSelectsApi();
  } catch {
    // A failed option lookup must not prevent the page from loading.
  }
  loadData();
});

useFieldAccess('dev:gen');
</script>

<template>
  <BusinessDataView
    :title="$t('dev.texts.codeGeneration')"
    resource="dev:gen"
    @restored="loadData"
    @open-deleted="clearBatchSelection"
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
      <ListCreateButton v-access:code="'dev:gen:edit'" @click="router.push('/dev/gen/config/new')">
        {{ $t('common.create') }}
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
              key: 'configure',
              access: 'dev:gen:detail',
              label: $t('dev.texts.generationConfiguration'),
              run: () => editConfiguration(record.id),
            },
            {
              key: 'handleDelete',
              access: 'dev:gen:delete',
              label: $t('dev.texts.delete'),
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>
  </BusinessDataView>
</template>
