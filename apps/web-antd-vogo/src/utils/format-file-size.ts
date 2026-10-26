const KB = 1024;
const MB = KB * 1024;
const GB = MB * 1024;

/** 把字节数显示为 B / KB / MB / GB。 */
export function formatFileSize(size: number): string {
  if (size < KB) return `${size} B`;
  if (size < MB) return `${(size / KB).toFixed(2)} KB`;
  if (size < GB) return `${(size / MB).toFixed(2)} MB`;
  return `${(size / GB).toFixed(2)} GB`;
}
