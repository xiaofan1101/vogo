import { requestClient } from '#/api/request';

/**
 * 把列表当前页或勾选的行（第一行是表头）交给后端生成导出文件。文件格式由后端按系统配置
 * 「导出 → 列表导出格式」决定（CSV 或 XLSX），从响应的 Content-Type 区分。
 */
export function exportTableFileApi(rows: readonly (readonly string[])[]) {
  return requestClient.download<{ data: Blob; headers: Record<string, string | undefined> }>(
    '/admin/table-export/file',
    { data: { rows }, method: 'POST', responseReturn: 'raw' },
  );
}
