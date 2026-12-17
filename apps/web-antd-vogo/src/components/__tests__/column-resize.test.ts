import type { ResizableTableColumn } from '../resizable-table/column-resize';

import { describe, expect, it } from 'vitest';

import {
  COLUMN_MIN_WIDTH,
  columnKey,
  RESIZE_KEY_ATTRIBUTE,
  resizedWidths,
  scrollWithColumnWidths,
  withResizableColumns,
} from '../resizable-table/column-resize';

/** 测试用的列：和页面一样带标题。 */
type TestColumn = ResizableTableColumn & { title?: string };

const COLUMNS: TestColumn[] = [
  { dataIndex: 'name', title: '名称', width: 200 },
  { dataIndex: ['owner', 'name'], title: '负责人', width: 160 },
  { key: 'status', title: '状态', width: 120 },
  { key: 'action', title: '操作', width: 90 },
];

/** 表头单元格上的属性：页面自己的加上列标识。 */
function headerAttributes(column: ResizableTableColumn | undefined) {
  return (column?.customHeaderCell as ((cell: unknown) => unknown) | undefined)?.(column);
}

/** 模拟表头：各列实际显示的宽度（表格比列宽之和宽时，多出的空间分给了各列）。 */
function renderedHeader(widths: Record<string, number>) {
  const root = document.createElement('div');
  const table = document.createElement('table');
  root.append(table);
  const row = table.createTHead().insertRow();
  for (const [key, width] of Object.entries(widths)) {
    const cell = document.createElement('th');
    row.append(cell);
    cell.setAttribute(RESIZE_KEY_ATTRIBUTE, key);
    cell.getBoundingClientRect = () => ({ width }) as DOMRect;
  }
  return root;
}

describe('table column resizing', () => {
  it('identifies a column by its key or data index', () => {
    expect(columnKey({ key: 'status' })).toBe('status');
    expect(columnKey({ dataIndex: 'name' })).toBe('name');
    expect(columnKey({ dataIndex: ['owner', 'name'] })).toBe('owner.name');
    const untitled: TestColumn = { title: '没有标识' };
    expect(columnKey(untitled)).toBeUndefined();
  });

  it('makes every column with a pixel width resizable except the last one', () => {
    const columns = withResizableColumns(COLUMNS, {})!;

    expect(columns.map((column) => column.resizable)).toEqual([true, true, true, undefined]);
    expect(columns[0]).toMatchObject({ minWidth: COLUMN_MIN_WIDTH, width: 200 });
  });

  it('tags every header cell so the displayed widths can be read before the first drag', () => {
    const columns = withResizableColumns(COLUMNS, {})!;

    expect(columns.map((column) => headerAttributes(column))).toEqual([
      { [RESIZE_KEY_ATTRIBUTE]: 'name' },
      { [RESIZE_KEY_ATTRIBUTE]: 'owner.name' },
      { [RESIZE_KEY_ATTRIBUTE]: 'status' },
      { [RESIZE_KEY_ATTRIBUTE]: 'action' },
    ]);
  });

  it('keeps header attributes the page set itself', () => {
    const [column] = withResizableColumns<TestColumn>(
      [
        { customHeaderCell: () => ({ class: 'sticky' }), dataIndex: 'name', width: 200 },
        COLUMNS[3]!,
      ],
      {},
    )!;

    expect(headerAttributes(column)).toEqual({
      class: 'sticky',
      [RESIZE_KEY_ATTRIBUTE]: 'name',
    });
  });

  it('applies dragged widths and leaves columns without a pixel width or marked not resizable alone', () => {
    const columns = withResizableColumns<TestColumn>(
      [
        { dataIndex: 'name', width: 200 },
        { dataIndex: 'note', width: '20%' },
        { dataIndex: 'fixed', resizable: false, width: 100 },
        { key: 'action', width: 90 },
      ],
      { name: 260 },
    )!;

    expect(columns.map((column) => [column.width, column.resizable])).toEqual([
      [260, true],
      ['20%', undefined],
      [100, false],
      [90, undefined],
    ]);
  });

  it('resizes the leaf columns of grouped headers', () => {
    const [group] = withResizableColumns<TestColumn>(
      [
        {
          children: [
            { dataIndex: 'a', width: 100 },
            { dataIndex: 'b', width: 100 },
          ],
          title: '分组',
        },
        { key: 'action', width: 90 },
      ],
      {},
    )!;

    expect(group?.children?.map((column) => column.resizable)).toEqual([true, true]);
  });

  it('scrolls by the sum of the column widths when the page did not set a scroll width', () => {
    const columns = withResizableColumns(COLUMNS, { name: 400 })!;

    expect(scrollWithColumnWidths(undefined, columns)).toEqual({ x: 770 });
    expect(scrollWithColumnWidths({ y: 300 }, columns)).toEqual({ x: 770, y: 300 });
    expect(scrollWithColumnWidths({ x: 'max-content' }, columns)).toEqual({ x: 770 });
    expect(
      scrollWithColumnWidths(undefined, [{ dataIndex: 'note', width: '20%' }]),
    ).toBeUndefined();
  });

  // 显式使用 Ant Design 省略时也遵循统一的列宽规则，保留页面指定的滚动高度。
  it('scrolls by the column widths instead of max-content when a column truncates its text', () => {
    const columns = withResizableColumns(
      [{ dataIndex: 'name', ellipsis: true, width: 200 }, ...COLUMNS.slice(1)],
      {},
    )!;

    expect(scrollWithColumnWidths({ x: 'max-content' }, columns)).toEqual({ x: 570 });
    expect(scrollWithColumnWidths({ x: 'max-content', y: 300 }, columns)).toEqual({
      x: 570,
      y: 300,
    });
    expect(scrollWithColumnWidths({ x: 1200 }, columns)).toEqual({ x: 1200 });
    expect(scrollWithColumnWidths({ x: 480, y: 300 }, columns)).toEqual({ x: 570, y: 300 });
    expect(scrollWithColumnWidths({ x: '100%' }, columns)).toEqual({ x: '100%' });
  });

  it('freezes every column at its displayed width on the first drag so the others do not jump', () => {
    const root = renderedHeader({ action: 100, name: 230, 'owner.name': 180, status: 130 });

    const widths = resizedWidths({}, root, 'name', 330.4);

    expect(widths).toEqual({ action: 100, name: 330, 'owner.name': 180, status: 130 });
  });

  it('only changes the dragged column afterwards and keeps it above the minimum', () => {
    const before = { name: 330, status: 130 };

    const widths = resizedWidths(before, undefined, 'status', 10);

    expect(widths).toEqual({ name: 330, status: COLUMN_MIN_WIDTH });
    expect(before).toEqual({ name: 330, status: 130 });
  });
});
