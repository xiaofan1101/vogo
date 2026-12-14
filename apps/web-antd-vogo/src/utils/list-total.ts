import { $t } from '#/locales';

/**
 * 大表列表（日志、会员、文件等）的总数后端只数到 10000 条：超过时接口返回 total=10000、totalCapped=true，
 * 也只能翻看前 10000 条。分页左侧的总数文字在这种情况下显示「10000+ 条」并提示用筛选条件缩小范围。
 */
export function listTotalText(
  total: number,
  totalCapped: boolean,
  plain?: (total: number) => string,
): string {
  if (totalCapped) {
    return $t('page.list.totalCapped', { total });
  }
  return plain ? plain(total) : '';
}
