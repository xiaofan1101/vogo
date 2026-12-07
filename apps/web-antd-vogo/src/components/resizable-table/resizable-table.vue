<script lang="ts" setup>
import type { TableProps } from 'ant-design-vue';

import type { StyleValue } from 'vue';

import type { ResizableTableColumn } from './column-resize';

import { computed, ref, useAttrs } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { Button, Table } from 'ant-design-vue';

import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { downloadCsv, toCsv } from '#/utils/csv';

import {
  COLUMN_MIN_WIDTH,
  columnKey,
  resizedWidths,
  scrollWithColumnWidths,
  withResizableColumns,
} from './column-resize';
import { currentPageRows, exportFileName } from './export-page';

/**
 * 页面里的表格：注册成 a-table 和 ATable（见 index.ts），所有页面模板里的表格都用它。
 * 先按字段权限去掉当前账号看不到的列，再给剩下的列加上拖动列宽；横向滚动宽度按剩下的列计算。
 * 分页的列表在分页条左边提供「导出当前页」。class、style 放在外层容器上，其余属性、事件和插槽原样交给
 * Ant Design 的 Table。
 */
defineOptions({ name: 'ResizableTable', inheritAttrs: false });

const props = defineProps<{
  columns?: TableProps['columns'];
  /** 列所属的字段权限资源；不写时沿用页面声明的资源 */
  dataFieldResource?: string;
  scroll?: TableProps['scroll'];
}>();
const emit = defineEmits<{ resizeColumn: [width: number, column: ResizableTableColumn] }>();

const attrs = useAttrs();
const tableRef = ref<{ $el?: HTMLElement }>();
const widths = ref<Record<string, number>>({});

const inherited = useFieldAccess();
const access = useFieldAccess(() => props.dataFieldResource ?? inherited.resource.value);

const visibleColumns = computed(() =>
  (props.columns as readonly ResizableTableColumn[] | undefined)?.filter((column) =>
    access.canView(column.dataIndex ?? column.key, props.dataFieldResource),
  ),
);
const columns = computed(
  () => withResizableColumns(visibleColumns.value, widths.value) as TableProps['columns'],
);
const scroll = computed(
  () =>
    scrollWithColumnWidths(
      props.scroll,
      columns.value as readonly ResizableTableColumn[] | undefined,
    ) as TableProps['scroll'],
);

function onResizeColumn(width: number, column: ResizableTableColumn) {
  const key = columnKey(column);
  if (!key) return;
  widths.value = resizedWidths(
    widths.value,
    tableRef.value?.$el,
    key,
    width,
    column.minWidth ?? COLUMN_MIN_WIDTH,
  );
  emit('resizeColumn', width, column);
}

function tableAttrs() {
  return Object.fromEntries(
    Object.entries(attrs).filter(([key]) => key !== 'class' && key !== 'style'),
  );
}

function rowCount(): number {
  const rows = attrs.dataSource ?? attrs['data-source'];
  return Array.isArray(rows) ? rows.length : 0;
}

// 只给分页的列表提供导出；弹窗、详情里不分页的小表格不提供，没有数据时也不提供。
function canExport(): boolean {
  return attrs.pagination !== false && rowCount() > 0;
}

// 表格是 small、middle 尺寸时分页条是小号，按钮和它一样高。
function exportButtonSize(): 'middle' | 'small' {
  return attrs.size === 'small' || attrs.size === 'middle' ? 'small' : 'middle';
}

function exportPage() {
  const root = tableRef.value?.$el;
  if (!root) return;
  const rows = currentPageRows(root, visibleColumns.value ?? []);
  downloadCsv(exportFileName(document.title, new Date()), toCsv(rows));
}
</script>

<template>
  <div
    class="app-table"
    :class="[{ 'app-table--exportable': canExport() }, $attrs.class]"
    :style="$attrs.style as StyleValue"
  >
    <Table
      ref="tableRef"
      v-bind="tableAttrs()"
      :columns="columns"
      :scroll="scroll"
      @resize-column="onResizeColumn"
    >
      <template v-for="(_, name) in $slots" #[name]="slotProps">
        <slot :name="name" v-bind="slotProps ?? {}"></slot>
      </template>
    </Table>
    <Button
      v-if="canExport()"
      class="app-table__export"
      data-test="table-export-page"
      :size="exportButtonSize()"
      @click="exportPage"
    >
      <template #icon><IconifyIcon icon="lucide:download" /></template>
      {{ $t('operations.common.exportCurrentPage') }}
    </Button>
  </div>
</template>

<style scoped>
.app-table {
  position: relative;
}

/* 导出按钮在分页条那一行的左边；Ant Design 的分页条上下各留 16px。 */
.app-table__export {
  position: absolute;
  bottom: 16px;
  left: 0;
}

/* 给按钮留出位置，分页条变长或换行时不会压到按钮上。 */
.app-table--exportable :deep(.ant-table-pagination) {
  padding-left: 10rem;
}
</style>
