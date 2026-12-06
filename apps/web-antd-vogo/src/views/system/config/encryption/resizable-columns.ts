import type { ComputedRef, Ref } from 'vue';

import { computed, reactive } from 'vue';

/** 拖动时一列最窄的宽度（像素）。 */
export const COLUMN_MIN_WIDTH = 80;

export interface WidthColumn {
  key: string;
  width: number;
}

export interface ResizableColumns<T extends WidthColumn> {
  /** 表格列：拖动过的列换成拖动后的宽度。 */
  columns: ComputedRef<T[]>;
  /** 绑定到表格的 resizeColumn 事件。 */
  onResize: (width: number, column: { key?: unknown }) => void;
  /** 绑定到表格的 scroll.x：各列宽之和，超过容器宽度时表格才横向滚动。 */
  scrollX: ComputedRef<number>;
}

/**
 * 表格列宽可以拖动（列上设 resizable）。默认各列宽之和不超过容器，表格不滚动，多出的空间按比例分给各列；
 * 把列拖宽到放不下时，表格自动出现横向滚动。container 是包住表格的元素，第一次拖动时从这里读各列实际显示的宽度。
 */
export function useResizableColumns<T extends WidthColumn>(
  baseColumns: () => T[],
  container: Ref<HTMLElement | undefined>,
): ResizableColumns<T> {
  const resized = reactive<Record<string, number>>({});

  const columns = computed(() =>
    baseColumns().map((column) =>
      column.key in resized ? { ...column, width: resized[column.key] ?? column.width } : column,
    ),
  );
  const scrollX = computed(() => columns.value.reduce((sum, column) => sum + column.width, 0));

  // 第一次拖动前记下各列实际显示的宽度：表格比列宽之和宽时，多出的空间分给了各列；不记下来，拖动后其他列会突然变窄。
  function keepRenderedWidths() {
    const cells = container.value?.querySelectorAll<HTMLElement>('.ant-table-thead > tr > th');
    const keys = baseColumns().map((column) => column.key);
    if (!cells || cells.length < keys.length) return;
    keys.forEach((key, index) => {
      const width = Math.round(cells[index]?.getBoundingClientRect().width ?? 0);
      if (width > 0) resized[key] = width;
    });
  }

  function onResize(width: number, column: { key?: unknown }) {
    const key = String(column.key ?? '');
    if (!baseColumns().some((base) => base.key === key)) return;
    if (Object.keys(resized).length === 0) keepRenderedWidths();
    resized[key] = Math.max(COLUMN_MIN_WIDTH, Math.round(width));
  }

  return { columns, onResize, scrollX };
}
