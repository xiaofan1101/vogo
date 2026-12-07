<script lang="ts" setup>
import type { TableProps } from 'ant-design-vue';

import type { ResizableTableColumn } from './column-resize';

import { computed, ref } from 'vue';

import { Table } from 'ant-design-vue';

import {
  COLUMN_MIN_WIDTH,
  columnKey,
  resizedWidths,
  scrollWithColumnWidths,
  withResizableColumns,
} from './column-resize';

/**
 * 可以拖动列宽的表格：注册成 a-table（见 index.ts），所有页面模板里的 <a-table> 都用它。
 * 除了列定义和横向滚动宽度，其余属性、事件和插槽原样交给 Ant Design 的 Table。
 */
defineOptions({ name: 'ResizableTable', inheritAttrs: false });

const props = defineProps<{
  columns?: TableProps['columns'];
  scroll?: TableProps['scroll'];
}>();
const emit = defineEmits<{ resizeColumn: [width: number, column: ResizableTableColumn] }>();

const tableRef = ref<{ $el?: HTMLElement }>();
const widths = ref<Record<string, number>>({});

const columns = computed(
  () =>
    withResizableColumns(
      props.columns as readonly ResizableTableColumn[] | undefined,
      widths.value,
    ) as TableProps['columns'],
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
</script>

<template>
  <Table
    ref="tableRef"
    v-bind="$attrs"
    :columns="columns"
    :scroll="scroll"
    @resize-column="onResizeColumn"
  >
    <template v-for="(_, name) in $slots" #[name]="slotProps">
      <slot :name="name" v-bind="slotProps ?? {}"></slot>
    </template>
  </Table>
</template>
