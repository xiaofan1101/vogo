const NEEDS_QUOTES = /[",\r\n]/;
// 以这些字符开头的单元格，Excel 打开时会当公式执行（CSV 注入）；前面加单引号按文字显示。纯数字（含正负号）照常保留。
const FORMULA_START = /^[=+\-@\t\r]/;
const PLAIN_NUMBER = /^[+-]?\d+(?:\.\d+)?$/;

/** 一个 CSV 单元格：防公式注入，含逗号、引号或换行时加引号。 */
export function csvCell(value: string): string {
  const safe = FORMULA_START.test(value) && !PLAIN_NUMBER.test(value) ? `'${value}` : value;
  return NEEDS_QUOTES.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe;
}

/** 整个 CSV 文件：带 BOM（Excel 打开时中文不乱码），每行以 CRLF 结尾。 */
export function toCsv(rows: readonly (readonly string[])[]): string {
  return `﻿${rows.map((row) => row.map((cell) => csvCell(cell)).join(',')).join('\r\n')}\r\n`;
}

export function downloadCsv(fileName: string, content: string): void {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName;
  link.click();
  URL.revokeObjectURL(url);
}
