import { formatDateTime } from '@vben/utils';

/**
 * 表格时间列的 customRender：后端返回的时间（含 UTC 的 RFC 3339 字符串）
 * 统一按界面时区显示为 YYYY-MM-DD HH:mm:ss，空值显示为空。
 */
export function renderDateTimeCell({ text }: { text?: null | string }): string {
  return formatDateTime(text ?? undefined);
}
