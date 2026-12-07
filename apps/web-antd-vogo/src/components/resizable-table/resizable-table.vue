<script lang="ts" setup>
import type { TableProps } from 'ant-design-vue';

import type { ResizableTableColumn } from './column-resize';

import { computed, ref } from 'vue';

import { Table } from 'ant-design-vue';

import { useFieldAccess } from '#/composables/use-field-access';

import {
  COLUMN_MIN_WIDTH,
  columnKey,
  resizedWidths,
  scrollWithColumnWidths,
  withResizableColumns,
} from './column-resize';

/**
 * 页面里的表格：注册成 a-table 和 ATable（见 index.ts），所有页面模板里的表格都用它。
 * 先按字段权限去掉当前账号看不到的列，再给剩下的列加上拖动列宽；横向滚动宽度按剩下的列计算。
 * 其余属性、事件和插槽原样交给 Ant Design 的 Table。
 */
defineOptions({ name: 'ResizableTable', inheritAttrs: false });

const props = defineProps<{
  columns?: TableProps['columns'];
  /** 列所属的字段权限资源；不写时沿用页面声明的资源 */
  dataFieldResource?: string;
  scroll?: TableProps['scroll'];
}>();
const emit = defineEmits<{ resizeColumn: [width: number, column: ResizableTableColumn] }>();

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
