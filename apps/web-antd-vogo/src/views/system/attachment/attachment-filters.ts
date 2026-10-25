import type { Dayjs } from 'dayjs';

/** 平台支持的附件存储驱动，与存储配置一致。 */
export const ATTACHMENT_DRIVERS = ['local', 's3', 'minio', 'oss'];

/** 上传时间按天筛选：开始日从零点算起，结束日当天全部包含（服务端上限不含）。 */
export function uploadedRangeParams(range?: [Dayjs, Dayjs] | null): {
  createdFrom?: string;
  createdTo?: string;
} {
  if (!range) return {};
  return {
    createdFrom: range[0].startOf('day').format(),
    createdTo: range[1].add(1, 'day').startOf('day').format(),
  };
}
