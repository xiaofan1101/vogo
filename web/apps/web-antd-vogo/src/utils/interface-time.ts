import type { Dayjs } from 'dayjs';

import { getCurrentTimezone } from '@vben/utils';

import dayjs from 'dayjs';

/** 末尾带 Z 或 ±hh:mm 偏移的时间已指明时刻，例如后端返回的 RFC 3339。 */
const OFFSET_SUFFIX = /(?:z|[+-]\d{2}:?\d{2})$/i;

/**
 * 现在，按界面时区（偏好设置里可改，formatDateTime 也按它显示）的日期和钟点：
 * 「今天」「当天零点」等都要从它算，不能用按浏览器时区的 dayjs()。
 */
export function interfaceNow(): Dayjs {
  return dayjs().tz(getCurrentTimezone());
}

/**
 * 读时间文字：带偏移的按它指明的时刻；不带偏移的（如选择器给出的 YYYY-MM-DD HH:mm:ss、YYYY-MM-DD）
 * 是界面上看到的钟点，按界面时区理解。结果的 format、startOf('day') 等都按界面时区算。
 */
export function parseInterfaceTime(text: string): Dayjs {
  const timezone = getCurrentTimezone();
  return OFFSET_SUFFIX.test(text.trim()) ? dayjs(text).tz(timezone) : dayjs.tz(text, timezone);
}
