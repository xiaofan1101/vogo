<script setup lang="ts">
import type { TableExportSelection } from '#/composables/use-table-batch-selection';

import { provideTableExport } from './resizable-table/table-export';
import TableExportButton from './resizable-table/table-export-button.vue';
import TableBatchActions from './table-batch-actions.vue';

defineProps<{ selection: TableExportSelection }>();
// 抽屉单独登记表格。父列表的导出按钮和勾选状态不参与抽屉导出。
const registry = provideTableExport();
</script>
<template>
  <div
    v-if="registry.available.value || selection.selectedCount"
    class="mb-3 flex flex-wrap items-center justify-between gap-2"
  >
    <TableBatchActions
      :selected-count="selection.selectedCount"
      @clear="selection.clearSelection"
    />
    <TableExportButton v-if="registry.available.value" class="ms-auto" :registry="registry" />
  </div>
  <slot :row-selection="selection.rowSelection"></slot>
</template>
