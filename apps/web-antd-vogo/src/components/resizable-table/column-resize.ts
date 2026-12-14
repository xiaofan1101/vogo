/** 拖动时一列最窄的宽度（像素）。 */
export const COLUMN_MIN_WIDTH = 80;
/** 表头单元格上记下列的标识，第一次拖动时按它读各列实际显示的宽度。 */
export const RESIZE_KEY_ATTRIBUTE = 'data-resize-key';

/** 表格列里和拖动列宽有关的部分（Ant Design 的列定义都满足）。 */
export interface ResizableTableColumn {
  children?: ResizableTableColumn[];
  customHeaderCell?: unknown;
  dataIndex?: unknown;
  ellipsis?: unknown;
  key?: unknown;
  minWidth?: number;
  resizable?: boolean;
  width?: number | string;
}

type HeaderCellAttributes = (column: unknown) => Record<string, unknown> | undefined;

/** 列的标识：key，没有时用 dataIndex（数组按「.」连起来）。 */
export function columnKey(column: ResizableTableColumn): string | undefined {
  const { dataIndex, key } = column;
  if (typeof key === 'string' && key !== '') return key;
  if (typeof key === 'number') return String(key);
  if (Array.isArray(dataIndex)) return dataIndex.join('.');
  if (typeof dataIndex === 'string' || typeof dataIndex === 'number') return String(dataIndex);
  return undefined;
}

function leafColumns<T extends ResizableTableColumn>(columns: readonly T[]): T[] {
  return columns.flatMap((column) =>
    column.children?.length ? leafColumns(column.children as T[]) : [column],
  );
}

/**
 * 给表格列加上拖动列宽：有像素宽度、有标识的列都可以拖，最后一列除外（它的拖动把手会伸出表格右边，多出一截横向滚动），
 * 页面写了 resizable: false 的也不动。拖动过的列换成拖动后的宽度；表头单元格带上列标识。分组表头只处理最底层的列。
 */
export function withResizableColumns<T extends ResizableTableColumn>(
  columns: readonly T[] | undefined,
  widths: Readonly<Record<string, number>>,
): T[] | undefined {
  if (!columns) return undefined;
  const last = leafColumns(columns).at(-1);
  const transform = (column: T): T => {
    if (column.children?.length) {
      return { ...column, children: (column.children as T[]).map((child) => transform(child)) };
    }
    const key = columnKey(column);
    if (!key || typeof column.width !== 'number') return column;
    const pageHeaderCell = column.customHeaderCell as HeaderCellAttributes | undefined;
    const resizable = column !== last && column.resizable !== false;
    return {
      ...column,
      customHeaderCell: (cell: unknown) => ({
        ...pageHeaderCell?.(cell),
        [RESIZE_KEY_ATTRIBUTE]: key,
      }),
      ...(resizable ? { minWidth: column.minWidth ?? COLUMN_MIN_WIDTH, resizable: true } : {}),
      width: widths[key] ?? column.width,
    };
  };
  return columns.map((column) => transform(column));
}

/**
 * 页面没设横向滚动宽度时，按各列宽之和滚动：表格至少占满容器，列拖宽到放不下时才出现横向滚动。
 * 页面设了 max-content 但有列要省略长文字（ellipsis）时也按列宽之和滚动：max-content 下 Ant Design 按内容排版，
 * 单行省略的列会按全文撑开，省略不生效；按列宽滚动时表格用固定布局，省略才生效。
 * 页面设了具体宽度的照用；有列不是像素宽度时算不出总宽，也不改。
 */
export function scrollWithColumnWidths<
  S extends undefined | { scrollToFirstRowOnChange?: boolean; x?: unknown; y?: unknown },
>(
  scroll: S,
  columns: readonly ResizableTableColumn[] | undefined,
): (NonNullable<S> & { x: number }) | S {
  if (!columns?.length) return scroll;
  const leaves = leafColumns(columns);
  const truncates = scroll?.x === 'max-content' && leaves.some((column) => column.ellipsis);
  if (scroll?.x !== undefined && !truncates) return scroll;
  const widths = leaves.map((column) => column.width);
  if (!widths.every((width): width is number => typeof width === 'number')) return scroll;
  const x = widths.reduce((sum, width) => sum + width, 0);
  return { ...scroll, x };
}

/**
 * 拖动一列后的各列宽度（返回新的对象）。第一次拖动时先把每一列定成当前显示的宽度：表格比列宽之和宽时，
 * 多出的空间按比例分给了各列，不定下来的话，拖动后其他列会突然变窄。
 */
export function resizedWidths(
  current: Readonly<Record<string, number>>,
  root: ParentNode | undefined,
  key: string,
  width: number,
  minWidth = COLUMN_MIN_WIDTH,
): Record<string, number> {
  const next: Record<string, number> = { ...current };
  if (Object.keys(current).length === 0 && root) {
    for (const cell of root.querySelectorAll<HTMLElement>(`th[${RESIZE_KEY_ATTRIBUTE}]`)) {
      const displayed = Math.round(cell.getBoundingClientRect().width);
      const cellKey = cell.getAttribute(RESIZE_KEY_ATTRIBUTE);
      if (cellKey && displayed > 0) next[cellKey] = displayed;
    }
  }
  next[key] = Math.max(minWidth, Math.round(width));
  return next;
}
