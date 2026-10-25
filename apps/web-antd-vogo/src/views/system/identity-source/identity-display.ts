import { $t } from '#/locales';

/** 目录身份的全部状态，账号页按这些状态筛选。 */
export const IDENTITY_ACCOUNT_STATUSES = ['active', 'disabled', 'revoked', 'missing', 'conflict'];

/** 同步记录的结果摘要：读到的人员、部门数量和将撤销的账号数；没有结果时显示占位。 */
export function runSummaryText(summary?: Record<string, unknown>): string {
  if (!summary || summary.users === undefined) return '—';
  return $t('identity.runSummary', {
    users: Number(summary.users ?? 0),
    departments: Number(summary.departments ?? 0),
    revoked: Number(summary.revoked ?? 0),
  });
}
