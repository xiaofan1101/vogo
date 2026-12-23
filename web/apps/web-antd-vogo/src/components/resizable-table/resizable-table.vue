<script lang="ts" setup>
import type { TableProps } from 'ant-design-vue';

import type { StyleValue } from 'vue';

import type { ResizableTableColumn } from './column-resize';

import type { ListSorting, SortResource } from '#/composables/use-list-sorting';

import {
  cloneVNode,
  computed,
  isVNode,
  onBeforeUnmount,
  onMounted,
  ref,
  shallowRef,
  useAttrs,
  watch,
} from 'vue';

import { useElementSize } from '@vueuse/core';
import { message, Table } from 'ant-design-vue';

import { useFieldAccess } from '#/composables/use-field-access';
import { sortableFields } from '#/composables/use-list-sorting';
import { formatListTotal, needsQuickJumper } from '#/composables/use-list-total';
import { $t } from '#/locales';
import { downloadTable } from '#/utils/table-file';

import {
  COLUMN_MIN_WIDTH,
  columnKey,
  resizedWidths,
  scrollWithColumnWidths,
  withResizableColumns,
} from './column-resize';
import { currentPageRows, exportFileName, pageCounts } from './export-page';
import { renderCellText } from './render-cell-text';
import { injectTableExport } from './table-export';
import TableExportButton from './table-export-button.vue';
import TableScrollbar from './table-scrollbar.vue';

/**
 * 页面里的表格：注册成 a-table 和 ATable（见 index.ts），所有页面模板里的表格都用它。
 * 先按字段权限去掉当前账号看不到的列，再给剩下的列加上拖动列宽；横向滚动宽度按剩下的列计算。
 * 分页默认显示当前条件下的总数。大表等需要自定义提示时沿用页面传入的 showTotal。
 * 分页的列表可以导出当前页或本页勾选行；文件由后端按系统配置生成 CSV 或 XLSX。
 * 在页面框架（BusinessDataView）里时登记给页面框架，由它在工具栏放「导出」按钮；不在时自己在分页条左边放按钮。
 * class、style 放在外层容器上，其余属性、事件和插槽原样交给 Ant Design 的 Table。
 */
defineOptions({ name: 'ResizableTable', inheritAttrs: false });

const props = withDefaults(
  defineProps<{
    columns?: TableProps['columns'];
    /** 列所属的字段权限资源；不写时沿用页面声明的资源 */
    dataFieldResource?: string;
    dataSource?: TableProps['dataSource'];
    disableExport?: boolean;
    loading?: TableProps['loading'];
    /** 不分页的独立主列表也可使用表体滚动。详情表、同页的多张表不传。 */
    mainTable?: boolean;
    pagination?: TableProps['pagination'];
    scroll?: TableProps['scroll'];
    size?: TableProps['size'];
    sorting?: ListSorting;
    sortResource?: SortResource;
    sortFields?: string[];
    localSort?: string[];
  }>(),
  {
    columns: undefined,
    sorting: undefined,
    sortResource: undefined,
    sortFields: undefined,
    localSort: undefined,
    dataFieldResource: undefined,
    dataSource: undefined,
    loading: false,
    scroll: undefined,
    size: 'middle',
    // pagination 包含布尔类型，未传时显式启用表格默认分页，只有 false 才关闭。
    pagination: () => ({}),
  },
);
const emit = defineEmits<{ resizeColumn: [width: number, column: ResizableTableColumn] }>();

const attrs = useAttrs();
const container = ref<HTMLElement>();
// 主表位于正文、单层权限容器、分栏的主内容区或主列表页签内。
// 抽屉、展开行和独立设置了纵向滚动的表格继续使用自己的布局。
const isMainTable = computed(
  () =>
    (props.mainTable || props.pagination !== false) &&
    props.scroll?.y === undefined &&
    container.value?.parentElement?.matches(
      '.business-data-view__body, .business-data-view__body > div, .business-data-view__body > .list-page-split > section, .business-data-view__body > .ant-tabs .ant-tabs-tabpane',
    ),
);
const { width: availableWidth } = useElementSize(container);
const NARROW_TABLE_WIDTH = 720;
const narrow = computed(
  () => availableWidth.value > 0 && availableWidth.value < NARROW_TABLE_WIDTH,
);
const tableRef = ref<{ $el?: HTMLElement }>();
const scrollBody = shallowRef<HTMLElement>();
// 有无纵向滚动时 Ant Design 渲染的表体元素不同。切换后要等表格按新设置渲染完再查找，渲染前查到的是旧结构。
function findScrollBody() {
  scrollBody.value =
    tableRef.value?.$el?.querySelector<HTMLElement>(
      props.scroll?.y === undefined ? '.ant-table-content' : '.ant-table-body',
    ) ?? undefined;
}
onMounted(findScrollBody);
watch(() => props.scroll?.y === undefined, findScrollBody, { flush: 'post' });
function scrollToTop() {
  if (scrollBody.value) scrollBody.value.scrollTop = 0;
}
defineExpose({ scrollToTop });

const widths = ref<Record<string, number>>({});

const inherited = useFieldAccess();
const access = useFieldAccess(() => props.dataFieldResource ?? inherited.resource.value);

const visibleColumns = computed(() =>
  (props.columns as readonly ResizableTableColumn[] | undefined)?.filter((column) =>
    access.canView(column.dataIndex ?? column.key, props.dataFieldResource),
  ),
);
const sortable = computed(() =>
  sortableFields(props.sortResource).filter(
    (key) => !props.sortFields || props.sortFields.includes(key),
  ),
);
const busy = computed(
  () =>
    props.loading === true ||
    (Boolean(props.loading) &&
      typeof props.loading === 'object' &&
      props.loading.spinning !== false),
);
const resizableColumns = computed(() => {
  const columns = (
    withResizableColumns(visibleColumns.value, widths.value) as TableProps['columns']
  )?.map((column) => {
    const field = String('dataIndex' in column ? column.dataIndex : column.key);
    const params = props.sorting?.params;
    let sortOrder: 'ascend' | 'descend' | null = null;
    if (params?.sortBy === field) sortOrder = params.sortDirection === 'asc' ? 'ascend' : 'descend';
    if (props.localSort?.includes(field)) {
      return {
        ...column,
        ...(params ? { sortOrder } : {}),
        sorter: (a: Record<string, unknown>, b: Record<string, unknown>) =>
          String(a[field] ?? '').localeCompare(String(b[field] ?? ''), undefined, {
            numeric: true,
          }),
      };
    }
    if (!props.sorting || !sortable.value.includes(field)) return column;
    return { ...column, sorter: true, sortOrder };
  });
  if (!columns || !narrow.value) return columns;
  // 窄容器中解除两侧固定，给中间内容留出可滚动的空间。
  return columns.map((column) => ({ ...column, fixed: false as const }));
});
const scroll = computed(
  () =>
    scrollWithColumnWidths(
      props.scroll,
      resizableColumns.value as readonly ResizableTableColumn[] | undefined,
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

/**
 * Ant Design 偶尔调用 bodyCell 时不带列定义（column 为空），页面模板直接读 column.dataIndex 会报错。
 * 这种调用不交给页面，单元格显示 Ant Design 的默认内容；其他插槽照常转交。
 */
function forwardsSlot(name: number | string, slotProps: unknown): boolean {
  return name !== 'bodyCell' || Boolean((slotProps as undefined | { column?: unknown })?.column);
}

function tableAttrs() {
  const forwarded = Object.fromEntries(
    Object.entries(attrs).filter(([key]) => key !== 'class' && key !== 'style'),
  );
  const selectionKey = 'row-selection' in attrs ? 'row-selection' : 'rowSelection';
  const selection = attrs[selectionKey] as TableProps['rowSelection'];
  if (selection && !selection.renderCell) {
    const renderCell: NonNullable<TableProps['rowSelection']>['renderCell'] = (
      _checked,
      _record,
      index,
      node,
    ) =>
      isVNode(node) && !node.props?.['aria-label'] && !node.props?.['aria-labelledby']
        ? cloneVNode(node, { 'aria-label': $t('operations.common.selectRow', { row: index + 1 }) })
        : node;
    forwarded[selectionKey] = { ...selection, renderCell };
  }
  const sorting = props.sorting;
  if (sorting) {
    const onChange = forwarded.onChange as TableProps['onChange'];
    const handler: NonNullable<TableProps['onChange']> = (page, filters, sorter, extra) => {
      if (extra.action !== 'sort') return onChange?.(page, filters, sorter, extra);
      const current = Array.isArray(sorter) ? sorter[0] : sorter;
      const key = String(current?.field ?? current?.columnKey ?? '');
      if (props.localSort?.length) {
        if (!current?.order || props.localSort.includes(key)) sorting.apply(key, current?.order);
        return;
      }
      if (!current?.order || sortable.value.includes(key)) {
        void sorting.change(key, current?.order).catch(() => {
          // 请求层已经提示错误，加载结束时 finish() 恢复上次成功的排序和页码。
        });
      }
    };
    forwarded.onChange = handler;
  }
  return forwarded;
}

const pagination = computed(() => {
  const options = props.pagination;
  if (options === false) return false;
  const total = options.total || props.dataSource?.length || 0;
  const pageSize = options.pageSize ?? options.defaultPageSize ?? 10;
  return {
    showQuickJumper: needsQuickJumper(total, pageSize),
    showSizeChanger: true,
    ...options,
    showTotal: options.showTotal ?? formatListTotal,
  };
});

// Ant Design 在总数为 0 或设置了 hideOnSinglePage 且只有一页时不渲染分页器。
const standaloneTotal = computed(() => {
  const options = pagination.value;
  if (options === false) return undefined;
  // 和表格内置分页保持一致，本地分页从数据源取总数。
  const total = options.total || props.dataSource?.length || 0;
  if (total === 0) {
    const loading = props.loading;
    // 首次加载也为分页栏占位，避免从空状态切换为数据时滚动条上下跳动。
    if (loading === true || (loading && loading.spinning !== false)) {
      return isMainTable.value ? '' : undefined;
    }
    return formatListTotal(0);
  }
  if (options.hideOnSinglePage && total <= (options.pageSize ?? options.defaultPageSize ?? 10)) {
    return options.showTotal?.(total, [1, total]);
  }
  return undefined;
});

// 只给有数据的分页列表提供导出。
const exportable = computed(
  () => !props.disableExport && props.pagination !== false && Boolean(props.dataSource?.length),
);

// 勾选了的行键（可能包括其他页上勾选的）。
function selectedKeyCount(): number {
  const selection = (attrs.rowSelection ?? attrs['row-selection']) as
    | undefined
    | { selectedRowKeys?: unknown[] };
  return selection?.selectedRowKeys?.length ?? 0;
}

const registry = injectTableExport();
const counts = () => pageCounts(tableRef.value?.$el);
let unregister: (() => void) | undefined;
onMounted(() => {
  unregister = registry?.register({
    element: () => tableRef.value?.$el,
    counts,
    exportable,
    busy,
    run: exportPage,
  });
});
onBeforeUnmount(() => unregister?.());

// 表格是 small、middle 尺寸时分页条是小号，按钮和它一样高。
function paginationSize(): 'middle' | 'small' {
  return props.size === 'small' || props.size === 'middle' ? 'small' : 'middle';
}

async function exportPage(selectedOnly: boolean) {
  const root = tableRef.value?.$el;
  if (!root) return;
  const selectedOnPage = selectedOnly ? pageCounts(root).selected : 0;
  if (selectedOnly && !selectedOnPage) {
    message.info($t('operations.common.exportEmpty'));
    return;
  }
  const rows = currentPageRows(root, visibleColumns.value ?? [], selectedOnly);
  await downloadTable(exportFileName(document.title, new Date()), rows);
  // 其他页上勾选的行不在当前页，取不到页面上显示的内容，提示用户翻到那一页再导出。
  const elsewhere = selectedKeyCount() - selectedOnPage;
  if (selectedOnly && elsewhere > 0) {
    message.warning(
      $t('operations.common.exportSelectedOnPage', { count: selectedOnPage, elsewhere }),
    );
  }
}
</script>

<template>
  <div
    ref="container"
    class="app-table"
    :class="[
      {
        'app-table--exportable': !registry && exportable,
        'app-table--main': isMainTable,
      },
      $attrs.class,
    ]"
    :style="$attrs.style as StyleValue"
  >
    <Table
      ref="tableRef"
      table-layout="fixed"
      :transform-cell-text="renderCellText"
      v-bind="tableAttrs()"
      :columns="resizableColumns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="pagination"
      :scroll="scroll"
      :size="size"
      @resize-column="onResizeColumn"
    >
      <template v-for="(_, name) in $slots" #[name]="slotProps">
        <slot v-if="forwardsSlot(name, slotProps)" :name="name" v-bind="slotProps ?? {}"></slot>
      </template>
    </Table>
    <TableScrollbar v-if="scrollBody" :body="scrollBody" />
    <div
      v-if="standaloneTotal !== undefined"
      class="app-table__total"
      :class="{ 'app-table__total--small': paginationSize() === 'small' }"
    >
      {{ standaloneTotal }}
    </div>
    <TableExportButton
      v-if="!registry && exportable"
      class="app-table__export"
      :read-counts="counts"
      :disabled="busy"
      :run="exportPage"
      :size="paginationSize()"
    />
  </div>
</template>

<style scoped>
.app-table {
  position: relative;
  min-width: 0;
}

/* 只在自定义条就绪后将原生横条高度设为零，保留触控板滚动。给原生滚动条写样式后浏览器不再画默认滑块，
   表体同时纵向滚动时要补上纵条的滑块，否则只剩一条空白槽。 */
.app-table
  :deep(
    .ant-table-container:has(> .table-scrollbar)
      > :is(.ant-table-content, .ant-table-body)::-webkit-scrollbar
  ) {
  width: 10px;
  height: 0;
}

.app-table
  :deep(
    .ant-table-container:has(> .table-scrollbar)
      > :is(.ant-table-content, .ant-table-body)::-webkit-scrollbar-thumb
  ) {
  background: hsl(var(--muted-foreground) / 60%);
  border-radius: 8px;
}

/* 表头和表体共用一张表，横向滚动、列宽与固定列保持同步。排除单元格里的嵌套表格。 */
.app-table--main,
.app-table--main > :deep(.ant-table-wrapper),
.app-table--main
  :deep(
    :is(.ant-spin-nested-loading, .ant-spin-container, .ant-table, .ant-table-container):not(
      .ant-table-cell *
    )
  ) {
  display: flex;
  flex: 1 0 auto;
  flex-direction: column;
  min-width: 0;
}

.app-table--main :deep(.ant-table-content:not(.ant-table-cell *)) {
  flex: 1 0 auto;
}

@media (width >= 768px) {
  /* 分栏由各栏自己分配空间，主表保持栏内滚动，避免长列表带动侧栏。 */
  .business-data-view--scroll .app-table--main,
  .list-page-split > section > .app-table--main {
    &:deep(.ant-table-content:not(.ant-table-cell *)) {
      flex-basis: var(--list-min-height);
      height: 0;

      /* Ant Design 开启横向滚动时内联设置了 overflow-y: hidden。 */
      overflow-y: auto !important;
    }

    &:deep(.ant-table-thead:not(.ant-table-cell *)) {
      position: sticky;
      top: 0;
      z-index: 3;
    }

    /* 只让空状态占满表头以下的区域，有数据时保持实际行高。 */
    &:deep(.ant-table-empty .ant-table-content:not(.ant-table-cell *) > table) {
      height: 100%;
    }

    &:deep(.ant-table-empty .ant-table-thead:not(.ant-table-cell *)) {
      height: 1px;
    }
  }
}

/* 小号分页器也要给三位数的条数选项留够空间。 */
.app-table :deep(.ant-pagination-options-size-changer) {
  min-inline-size: 7.5em;
}

/* 总数提示可能比整行还长，允许它在分页栏内换行。 */
.app-table :deep(.ant-pagination .ant-pagination-total-text) {
  flex-shrink: 1;
  min-inline-size: 0;
  height: auto;
  overflow-wrap: anywhere;
}

.app-table__total {
  padding-block: 16px;
  text-align: end;
}

.app-table--main > .app-table__total {
  min-height: 32px;
  padding-block: 0;
  margin-block: 16px;
  line-height: 32px;
}

.app-table--main > .app-table__total--small {
  min-height: 24px;
  line-height: 24px;
}

/* 导出按钮在分页条那一行的左边；Ant Design 的分页条上下各留 16px。 */
.app-table__export {
  position: absolute;
  inset-inline-start: 0;
  bottom: 16px;
}

/* 给按钮留出位置，分页条变长或换行时不会压到按钮上。 */
.app-table--exportable .app-table__total,
.app-table--exportable :deep(.ant-table-pagination) {
  padding-inline-start: 10rem;
}
</style>
