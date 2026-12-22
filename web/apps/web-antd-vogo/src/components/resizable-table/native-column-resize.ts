import type { ObjectDirective } from 'vue';

import { COLUMN_MIN_WIDTH } from './column-resize';

/** 拖动把手上的标记，卸载时按它找回并移除。 */
const HANDLE_ATTRIBUTE = 'data-column-resize-handle';
/** 拖动把手的宽度（像素），一半在本列、一半在下一列。 */
const HANDLE_WIDTH = 8;

const cleanups = new WeakMap<HTMLTableElement, () => void>();

function headerCells(table: HTMLTableElement): HTMLTableCellElement[] {
  const row = table.querySelector('thead tr');
  return row ? [...row.querySelectorAll<HTMLTableCellElement>('th')] : [];
}

/** 第一次拖动时把每一列定成当前显示的宽度，表格改为固定布局，之后只改被拖的那一列。 */
function freezeColumns(table: HTMLTableElement, cells: HTMLTableCellElement[]) {
  if (table.style.tableLayout === 'fixed') return;
  const widths = cells.map((cell) => Math.round(cell.getBoundingClientRect().width));
  cells.forEach((cell, index) => {
    cell.style.width = `${widths[index]}px`;
  });
  table.style.tableLayout = 'fixed';
}

/** 表格宽度取各列之和，至少占满容器；放不下时由外层容器横向滚动。 */
function fitTable(table: HTMLTableElement, cells: HTMLTableCellElement[]) {
  const total = cells.reduce((sum, cell) => sum + (Number.parseFloat(cell.style.width) || 0), 0);
  table.style.width = `${total}px`;
  table.style.minWidth = '100%';
}

function startDrag(event: MouseEvent, table: HTMLTableElement, cell: HTMLTableCellElement) {
  if (event.button !== 0) return;
  event.preventDefault();
  event.stopPropagation();
  const cells = headerCells(table);
  freezeColumns(table, cells);
  const startX = event.clientX;
  const startWidth = Number.parseFloat(cell.style.width) || cell.getBoundingClientRect().width;
  // 从右往左的页面里列的末端在左边，往左拖才是变宽。
  const towardEnd = getComputedStyle(table).direction === 'rtl' ? -1 : 1;
  const move = (moveEvent: MouseEvent) => {
    const width = Math.max(
      COLUMN_MIN_WIDTH,
      Math.round(startWidth + (moveEvent.clientX - startX) * towardEnd),
    );
    cell.style.width = `${width}px`;
    fitTable(table, cells);
  };
  const stop = () => {
    document.removeEventListener('mousemove', move);
    document.removeEventListener('mouseup', stop);
  };
  document.addEventListener('mousemove', move);
  document.addEventListener('mouseup', stop);
}

function attachHandles(table: HTMLTableElement) {
  // 最后一列不加：它的把手会伸出表格末端，多出一截横向滚动。
  const handles = headerCells(table)
    .slice(0, -1)
    .map((cell) => {
      const handle = document.createElement('span');
      handle.setAttribute(HANDLE_ATTRIBUTE, '');
      handle.setAttribute('aria-hidden', 'true');
      Object.assign(handle.style, {
        cursor: 'col-resize',
        height: '100%',
        insetInlineEnd: `${-HANDLE_WIDTH / 2}px`,
        position: 'absolute',
        top: '0',
        width: `${HANDLE_WIDTH}px`,
        zIndex: '1',
      });
      if (getComputedStyle(cell).position === 'static') cell.style.position = 'relative';
      handle.addEventListener('mousedown', (event) => startDrag(event, table, cell));
      cell.append(handle);
      return handle;
    });
  cleanups.set(table, () => handles.forEach((handle) => handle.remove()));
}

/**
 * 原生 <table> 的列宽拖动（Ant Design 表格见 resizable-table.vue）：表头第一行除最后一列外，每列末端（从左往右的页面是右边）加一个拖动把手。
 * 用法：<table v-resizable-columns>，外层容器要能横向滚动（overflow-x: auto）。
 */
export const resizableColumnsDirective: ObjectDirective<HTMLTableElement> = {
  beforeUnmount(table) {
    cleanups.get(table)?.();
    cleanups.delete(table);
  },
  mounted(table) {
    attachHandles(table);
  },
};
