<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { GenApi } from '#/api/dev/gen';

import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { deleteGenCodesApi, getGenCodesListApi } from '#/api/dev/gen';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import ListRefreshButton from '#/components/list-refresh-button.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'HistoryList' });

const emit = defineEmits<{
  select: [id: string];
  deleted: [ids: string[]];
}>();

const loading = ref(false);
const searchForm = reactive({ varName: '' });
const pagination = reactive({ current: 1, pageSize: 6, total: 0 });
const rows = ref<GenApi.CodesItem[]>([]);

const columns = computed(() => [
  { dataIndex: 'tableName', ellipsis: true, title: $t('dev.texts.databaseTable'), width: 180 },
  {
    dataIndex: 'tableComment',
    ellipsis: true,
    title: $t('dev.texts.tableDescription'),
    width: 160,
  },
  { dataIndex: 'varName', ellipsis: true, title: $t('dev.texts.entityName'), width: 160 },
  { dataIndex: 'genType', title: $t('dev.texts.type'), width: 90 },
  { dataIndex: 'genStatus', title: $t('dev.texts.status'), width: 90 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    ellipsis: true,
    title: $t('dev.texts.createdAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(2, 170),
]);

async function loadData(): Promise<void> {
  const request = sorting.start();
  loading.value = true;
  try {
    const { current, pageSize } = pagination;
    const result = await getGenCodesListApi({
      ...sorting.params,
      page: current,
      pageSize,
      varName: applied.value.varName.trim() || undefined,
    });
    if (!request.current()) return;
    // 删空末页后重新请求最后一个有效页，跨页批量删除可能一次减少多页。
    const lastPage = Math.max(1, Math.ceil(result.total / pageSize));
    if (current > lastPage) {
      pagination.current = lastPage;
      return loadData();
    }
    if (!request.accept()) return;
    rows.value = result.items;
    pagination.total = result.total;
  } catch {
    // 请求层已提示，历史刷新失败不影响已经完成的配置保存或生成。
  } finally {
    if (request.finish()) loading.value = false;
  }
}

function changePage(page: TablePaginationConfig) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? pagination.pageSize;
  void loadData();
}

const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<GenApi.CodesItem>({
  deleteRequest: deleteHistory,
  onSuccess: loadData,
});

async function deleteHistory(ids: string[]) {
  await deleteGenCodesApi(ids);
  rows.value = rows.value.filter((row) => !ids.includes(row.id));
  emit('deleted', ids);
}

function handleDelete(row: GenApi.CodesItem) {
  Modal.confirm({
    content: $t(
      'dev.texts.deleteTheGenerationConfigurationForArg0ThisOnlyDeletesTheConfigurationRe',
      { arg0: row.tableName },
    ),
    onOk: async () => {
      await deleteHistory([row.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('dev.texts.deletedSuccessfully'));
      await loadData();
    },
    title: $t('dev.texts.deleteHistoryRecord'),
  });
}

const { applied, refresh, search, sorting } = useListQuery({
  filters: () => searchForm,
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

defineExpose({ refresh });
onMounted(loadData);
</script>

<template>
  <div class="history-list">
    <div class="mb-3">
      <div class="font-medium">{{ $t('dev.texts.history') }}</div>
    </div>
    <ListPageToolbar class="mb-4">
      <template #search>
        <a-form layout="inline" @submit.prevent>
          <a-form-item :label="$t('dev.texts.entityName')" data-field="varName" data-field-query>
            <a-input-search
              v-model:value="searchForm.varName"
              allow-clear
              :placeholder="$t('dev.texts.enterAnEntityName')"
              @search="search"
            />
          </a-form-item>
        </a-form>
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
      <template #actions>
        <ListRefreshButton :loading="loading" @click="refresh" />
      </template>
    </ListPageToolbar>

    <a-table
      class="history-list__table"
      :columns="columns"
      :data-source="rows"
      :loading="loading"
      :pagination="{ ...pagination, showSizeChanger: true, size: 'small' }"
      :sorting="sorting"
      sort-resource="gen"
      :row-selection="batchRowSelection"
      row-key="id"
      size="small"
      table-layout="fixed"
      @change="changePage"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'genStatus'">
          <a-tag :color="record.genStatus === 1 ? 'green' : 'default'">
            {{ record.genStatus === 1 ? $t('dev.texts.generated') : $t('dev.texts.saved') }}
          </a-tag>
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'handleContinue',
              label: $t('dev.texts.continueConfiguration'),
              run: () => emit('select', record.id),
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
  </div>
</template>

<style scoped>
.history-list__table :deep(.ant-table-cell) {
  padding: 8px;
}

.history-list__table :deep(.ant-btn-link) {
  padding-inline: 2px;
}
</style>
