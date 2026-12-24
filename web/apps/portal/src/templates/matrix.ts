const DEFAULT_COLUMNS = 3;
const WIDE_COLUMNS = 4;

/** 能力、案例这类方格在桌面上的列数：默认三列；数量正好是四的倍数时排四列，每行都是满的。 */
export function matrixColumns(count: number): number {
  if (count < DEFAULT_COLUMNS) return count;
  return count % WIDE_COLUMNS === 0 ? WIDE_COLUMNS : DEFAULT_COLUMNS;
}
