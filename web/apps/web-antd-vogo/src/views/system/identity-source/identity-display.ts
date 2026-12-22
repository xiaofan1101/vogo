/** 目录身份的全部状态，账号页按这些状态筛选。 */
export const IDENTITY_ACCOUNT_STATUSES = ['active', 'disabled', 'revoked', 'missing', 'conflict'];

// 同步结果写入前只有排队耗时等元数据，此时各项计数均未知。
export function runCount(
  summary: Record<string, unknown> | undefined,
  field: 'departments' | 'revoked' | 'users',
) {
  return summary?.users === undefined ? '—' : Number(summary[field] ?? 0);
}
