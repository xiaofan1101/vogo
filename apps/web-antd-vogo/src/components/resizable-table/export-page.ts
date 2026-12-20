import type { ResizableTableColumn } from './column-resize';

// Ant Design 在列定义之外加的单元格：勾选列、展开列、表头的滚动条占位。
const EXTRA_CELLS =
  '.ant-table-selection-column, .ant-table-row-expand-icon-cell, .ant-table-cell-scrollbar';
const UNSAFE_FILE_NAME = /[\\/:*?"<>|]/g;

function leafColumns(columns: readonly ResizableTableColumn[]): ResizableTableColumn[] {
  return columns.flatMap((column) => (column.children ? leafColumns(column.children) : [column]));
}

function isActionColumn(column: ResizableTableColumn | undefined): boolean {
  // 操作按钮和同级移动控件没有业务数据，数字排序列仍然按可见值导出。
  return (
    column?.key === 'siblingOrder' || column?.key === 'action' || column?.dataIndex === 'action'
  );
}

// 页面上看不到的文字：开关里同时放着开、关两段文字，只显示当前状态那段；读屏专用的隐藏内容。
const HIDDEN_TEXT =
  '.ant-switch-checked .ant-switch-inner-unchecked, .ant-switch:not(.ant-switch-checked) .ant-switch-inner-checked, [aria-hidden="true"]';

function isShown(element: Element | null): boolean {
  if (!element || element.closest(HIDDEN_TEXT)) return false;
  // 浏览器能判断时，再排除 display: none、visibility: hidden 的元素。
  return element.checkVisibility?.({ visibilityProperty: true }) ?? true;
}

/** 单元格里显示的文字：每段文字去掉首尾空白，段与段之间用空格隔开（例如几个标签）。 */
function cellText(cell: Element): string {
  const parts: string[] = [];
  const walker = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const text = node.textContent?.trim();
    if (text && isShown(node.parentElement)) parts.push(text);
  }
  return parts.join(' ');
}

// 展开行中可能还有其他表格。计数和下载只取本表 tbody 的直接数据行。
function pageRows(root: HTMLElement) {
  const body = root.querySelector('tbody.ant-table-tbody');
  return body ? [...body.children].filter((row) => row.matches('tr.ant-table-row')) : [];
}
function isSelected(row: Element) {
  return row.classList.contains('ant-table-row-selected');
}
/** 生成模块的本页、选中导出由服务端按配置的导出列生成。仅取本表实际展开的行键。 */
export function currentPageIds(root: HTMLElement | undefined, selectedOnly: boolean) {
  return (root ? pageRows(root) : [])
    .filter((row) => !selectedOnly || isSelected(row))
    .map((row) => (row instanceof HTMLElement ? row.dataset.rowKey : undefined))
    .filter((id): id is string => !!id);
}

export function pageCounts(root?: HTMLElement) {
  const rows = root ? pageRows(root) : [];
  return { count: rows.length, selected: rows.filter((row) => isSelected(row)).length };
}

/**
 * 表格当前页看到的内容：第一行是表头，其后每行一条数据，文字和页面上显示的一样（状态显示文字而不是编码）。
 * selectedOnly 时只取勾选了的行。不含勾选列、展开列和操作列；被字段权限隐藏的列本来就不在表格里。
 */
export function currentPageRows(
  root: HTMLElement,
  columns: readonly ResizableTableColumn[],
  selectedOnly = false,
): string[][] {
  const leaves = leafColumns(columns);
  const visibleText = (row: Element) =>
    [...row.children]
      .filter((cell) => !cell.matches(EXTRA_CELLS))
      .filter((_, index) => !isActionColumn(leaves[index]))
      .map((cell) => cellText(cell));
  const lastHeaderRow = root.querySelector('thead.ant-table-thead')?.lastElementChild;
  const header = lastHeaderRow ? visibleText(lastHeaderRow) : [];
  const body = pageRows(root)
    .filter((row) => !selectedOnly || isSelected(row))
    .map((row) => visibleText(row));
  return [header, ...body];
}

const pad = (value: number) => String(value).padStart(2, '0');

/** 导出文件名（不含后缀）：页面标题（浏览器标题里「 - 」前面的部分）加导出时间，去掉文件名里不能用的字符。 */
export function exportFileName(documentTitle: string, now: Date): string {
  const title = documentTitle.split(' - ')[0]?.trim().replaceAll(UNSAFE_FILE_NAME, '') || 'table';
  const date = `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}`;
  const time = `${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}`;
  return `${title}-${date}-${time}`;
}
