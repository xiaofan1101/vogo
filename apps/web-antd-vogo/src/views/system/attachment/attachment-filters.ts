import { parseInterfaceTime } from '#/utils/interface-time';

import { STORAGE_DRIVERS } from '../storage-config/storage-drivers';

/** 平台支持的附件存储驱动，与存储配置一致。 */
export const ATTACHMENT_DRIVERS: string[] = STORAGE_DRIVERS;

/**
 * 上传时间按天筛选（YYYY-MM-DD）：开始日从零点算起，结束日当天全部包含（服务端上限不含）。
 * 日期按界面时区，发出带界面时区偏移的 RFC 3339。
 */
export function uploadedRangeParams(range?: [string, string]): {
  createdFrom?: string;
  createdTo?: string;
} {
  if (!range) return {};
  return {
    createdFrom: parseInterfaceTime(range[0]).startOf('day').format(),
    createdTo: parseInterfaceTime(range[1]).add(1, 'day').startOf('day').format(),
  };
}
