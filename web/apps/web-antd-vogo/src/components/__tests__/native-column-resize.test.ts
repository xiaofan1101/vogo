import { afterEach, describe, expect, it } from 'vitest';

import { resizableColumnsDirective } from '../resizable-table/native-column-resize';

const mounted = resizableColumnsDirective.mounted as unknown as (table: HTMLTableElement) => void;
const beforeUnmount = resizableColumnsDirective.beforeUnmount as unknown as (
  table: HTMLTableElement,
) => void;

/** 三列的原生表格，各列显示宽度依次是 200、150、100。 */
function renderTable() {
  document.body.innerHTML =
    '<div><table><thead><tr><th>模块</th><th>请求量</th><th>错误率</th></tr></thead><tbody><tr><td>a</td><td>b</td><td>c</td></tr></tbody></table></div>';
  const table = document.querySelector('table')!;
  const cells = [...table.querySelectorAll('th')];
  cells.forEach((cell, index) => {
    cell.getBoundingClientRect = () => ({ width: [200, 150, 100][index]! }) as DOMRect;
  });
  mounted(table);
  return { cells, table };
}

function drag(handle: Element, from: number, to: number) {
  handle.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0, clientX: from }));
  document.dispatchEvent(new MouseEvent('mousemove', { bubbles: true, clientX: to }));
  document.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, clientX: to }));
}

afterEach(() => {
  document.body.innerHTML = '';
});

describe('resizable columns on plain tables', () => {
  it('adds a drag handle to every header cell except the last', () => {
    const { cells } = renderTable();

    expect(
      cells.map((cell) => cell.querySelectorAll('[data-column-resize-handle]').length),
    ).toEqual([1, 1, 0]);
  });

  it('widens the dragged column, keeps the others at their displayed width and widens the table', () => {
    const { cells, table } = renderTable();

    drag(cells[0]!.querySelector('[data-column-resize-handle]')!, 100, 160);

    expect(cells.map((cell) => cell.style.width)).toEqual(['260px', '150px', '100px']);
    expect(table.style.tableLayout).toBe('fixed');
    expect(table.style.width).toBe('510px');
    expect(table.style.minWidth).toBe('100%');
  });

  // 从右往左的语言（阿拉伯语）下把手在列的末端，也就是左边，往左拖是变宽。浏览器里表格的 direction 从页面的 dir 继承，
  // jsdom 不推算继承，这里直接给表格设置。
  it('puts the handle at the end of the column and widens it when dragged toward the end in right-to-left pages', () => {
    const { cells, table } = renderTable();
    table.style.direction = 'rtl';
    const handle = cells[0]!.querySelector<HTMLElement>('[data-column-resize-handle]')!;

    drag(handle, 300, 240);

    expect(handle.style.insetInlineEnd).toBe('-4px');
    expect(handle.style.right).toBe('');
    expect(cells[0]!.style.width).toBe('260px');
  });

  it('stops following the mouse after the button is released and keeps a minimum width', () => {
    const { cells } = renderTable();
    const handle = cells[1]!.querySelector('[data-column-resize-handle]')!;

    drag(handle, 100, -400);
    document.dispatchEvent(new MouseEvent('mousemove', { bubbles: true, clientX: 600 }));

    expect(cells[1]!.style.width).toBe('80px');
  });

  it('removes the handles when the table goes away', () => {
    const { cells, table } = renderTable();

    beforeUnmount(table);

    expect(
      cells.flatMap((cell) => [...cell.querySelectorAll('[data-column-resize-handle]')]),
    ).toEqual([]);
  });
});
