import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';
import { joinList } from '#/utils/list-text';
export const t = (key: string, params: Record<string, unknown> = {}) =>
  $t(`flow-center.${key}`, params);
export const timeText = (value?: string) => formatDateTime(value) || '—';
export const statusColor = (s: string) =>
  ({
    approved: 'green',
    rejected: 'red',
    running: 'blue',
    returned: 'orange',
    blocked: 'red',
    cancelled: 'default',
    withdrawn: 'default',
    pending: 'blue',
    read: 'green',
  })[s] || 'default';
/** 任务的 cancelled 是不用再办了（别人已经办完、流程已结束），不是流程被终止。 */
export const taskStatusText = (status: string) =>
  t(status === 'cancelled' ? 'taskCancelled' : status);
/** 「张三、李四」；没有全部列出来时写成「张三、李四等 5 人」。 */
export function peopleText(names: string[], total: number) {
  const listed = joinList(names);
  return total > names.length ? t('peopleMore', { names: listed, total }) : listed;
}
export const requestKey = () => crypto.randomUUID();
