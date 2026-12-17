<script lang="ts" setup>
import type { GenApi } from '#/api/dev/gen';

import { computed, onMounted, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { deleteGenCodesApi, getGenCodesListApi, getGenDetailApi } from '#/api/dev/gen';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import ListRefreshButton from '#/components/list-refresh-button.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'HistoryList' });

const emit = defineEmits<{
  select: [detail: GenApi.CodesDetail];
}>();

const loading = ref(false);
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

async function loadData() {
  loading.value = true;
  try {
    const result = await getGenCodesListApi({ page: 1, pageSize: 100 });
    rows.value = result.items || [];
  } finally {
    loading.value = false;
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

async function handleContinue(row: GenApi.CodesItem) {
  const detail = await getGenDetailApi(row.id);
  emit('select', detail);
}

function handleDelete(row: GenApi.CodesItem) {
  Modal.confirm({
    content: $t(
      'dev.texts.deleteTheGenerationConfigurationForArg0ThisOnlyDeletesTheConfigurationRe',
      { arg0: row.tableName },
    ),
    onOk: async () => {
      await deleteGenCodesApi([row.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('dev.texts.deletedSuccessfully'));
      await loadData();
    },
    title: $t('dev.texts.deleteHistoryRecord'),
  });
}

function refresh() {
  clearBatchSelection();
  return loadData();
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="history-list">
    <div class="mb-3">
      <div class="font-medium">{{ $t('dev.texts.history') }}</div>
    </div>
    <ListPageToolbar class="mb-4">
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
      :pagination="{ pageSize: 6, size: 'small' }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="small"
      table-layout="fixed"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'genStatus'">
          <a-tag :color="record.genStatus === 2 ? 'green' : 'default'">
            {{ record.genStatus === 2 ? $t('dev.texts.generated') : $t('dev.texts.saved') }}
          </a-tag>
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'handleContinue',
              label: $t('dev.texts.continueConfiguration'),
              run: () => handleContinue(record),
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
