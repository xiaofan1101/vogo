/**
 * 后端返回的时间是 UTC 的 RFC 3339（例如 2026-12-09T03:30:47Z），直接截取文字得到的是 UTC 的日期和钟点。
 * 官网按访客浏览器所在的时区显示；没有时间或无法解析时返回空字符串。
 */
function localParts(value: string | undefined) {
  if (!value) return undefined;
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return undefined;
  const pad = (part: number) => String(part).padStart(2, '0');
  return {
    date: `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`,
    time: `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`,
  };
}

/** 本地日期 YYYY-MM-DD。 */
export function formatLocalDate(value?: string): string {
  return localParts(value)?.date ?? '';
}

/** 本地日期和时间 YYYY-MM-DD HH:mm:ss。 */
export function formatLocalDateTime(value?: string): string {
  const parts = localParts(value);
  return parts ? `${parts.date} ${parts.time}` : '';
}
