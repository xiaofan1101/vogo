import { downloadFileFromBlob } from '@vben/utils';

import { exportTableFileApi } from '#/api/core/table-export';

const XLSX_TYPE = 'spreadsheetml';

/**
 * 把表格内容（第一行是表头）生成导出文件并下载：格式由后端按系统配置决定，文件名后缀按返回的类型加
 * （.xlsx 或 .csv）。
 */
export async function downloadTable(
  baseName: string,
  rows: readonly (readonly string[])[],
): Promise<void> {
  const response = await exportTableFileApi(rows);
  const contentType = response.headers['content-type'] ?? response.data.type;
  const extension = contentType.includes(XLSX_TYPE) ? 'xlsx' : 'csv';
  downloadFileFromBlob({ fileName: `${baseName}.${extension}`, source: response.data });
}
