import { ref } from 'vue';

import { describe, expect, it } from 'vitest';

import {
  COLUMN_MIN_WIDTH,
  useResizableColumns,
} from '../system/config/encryption/resizable-columns';

const BASE = [
  { key: 'node', width: 220 },
  { key: 'check', width: 200 },
  { key: 'seenAt', width: 170 },
];

/** 模拟表头：各列实际显示的宽度（表格比列宽之和宽时，多出的空间分给了各列）。 */
function renderedHeader(widths: number[]) {
  const container = document.createElement('div');
  const head = container.appendChild(document.createElement('table')).createTHead();
  head.className = 'ant-table-thead';
  const row = head.insertRow();
  for (const width of widths) {
    const cell = row.appendChild(document.createElement('th'));
    cell.getBoundingClientRect = () => ({ width }) as DOMRect;
  }
  return container;
}

describe('resizable encryption table columns', () => {
  it('starts with the configured widths, so the table fits without scrolling', () => {
    const { columns, scrollX } = useResizableColumns(() => BASE, ref());

    expect(columns.value.map((column) => column.width)).toEqual([220, 200, 170]);
    expect(scrollX.value).toBe(590);
  });

  it('keeps the other columns at their displayed width and widens the table when a column is dragged', () => {
    const container = ref<HTMLElement>(renderedHeader([300, 270, 230]));
    const { columns, onResize, scrollX } = useResizableColumns(() => BASE, container);

    onResize(420.4, { key: 'node' });

    expect(columns.value.map((column) => column.width)).toEqual([420, 270, 230]);
    expect(scrollX.value).toBe(920);
  });

  it('keeps a dragged column from getting narrower than the minimum and ignores unknown columns', () => {
    const { columns, onResize, scrollX } = useResizableColumns(() => BASE, ref());

    onResize(500, { key: 'unknown' });
    expect(scrollX.value).toBe(590);

    onResize(10, { key: 'node' });
    expect(columns.value[0]?.width).toBe(COLUMN_MIN_WIDTH);
  });
});
