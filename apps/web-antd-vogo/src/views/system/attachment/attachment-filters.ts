import dayjs from 'dayjs';

import { STORAGE_DRIVERS } from '../storage-config/storage-drivers';

/** 平台支持的附件存储驱动，与存储配置一致。 */
export const ATTACHMENT_DRIVERS: string[] = STORAGE_DRIVERS;

/** 上传时间按天筛选（YYYY-MM-DD）：开始日从零点算起，结束日当天全部包含（服务端上限不含）。 */
export function uploadedRangeParams(range?: [string, string]): {
  createdFrom?: string;
  createdTo?: string;
} {
  if (!range) return {};
  return {
    createdFrom: dayjs(range[0]).startOf('day').format(),
    createdTo: dayjs(range[1]).add(1, 'day').startOf('day').format(),
  };
}
