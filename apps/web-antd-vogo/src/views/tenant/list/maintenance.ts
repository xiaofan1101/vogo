import type { TenantApi } from '#/api/tenant/tenant';

import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';
import { joinList, labelValue } from '#/utils/list-text';

type MaintenanceItem = Pick<
  TenantApi.Item,
  | 'archiveState'
  | 'id'
  | 'maintenance'
  | 'maintenanceStartedAt'
  | 'maintenanceStartedByName'
  | 'taskRunning'
>;

/** 悬停「维护中」时的详情：进入维护的时间和设维护的人。 */
export function maintenanceDetail(
  item: Pick<TenantApi.Item, 'maintenanceStartedAt' | 'maintenanceStartedByName'>,
): string {
  return joinList([
    labelValue($t('tenant.maintenance.startedAt'), formatDateTime(item.maintenanceStartedAt)),
    labelValue($t('tenant.maintenance.startedBy'), item.maintenanceStartedByName || '—'),
  ]);
}

/** 能否设为维护或解除维护：平台租户不能；有排队或进行中的备份、归档、恢复时不能解除（后端同样校验）。 */
export function canToggleMaintenance(item: MaintenanceItem): boolean {
  if (item.id === 'default') return false;
  return !item.maintenance || !item.taskRunning;
}

/** 能否归档：只有单独设了维护、没有别的任务、这次维护期间还没有完成的归档时可以（失败的可以重新归档）。 */
export function canArchive(item: MaintenanceItem): boolean {
  return (
    item.id !== 'default' &&
    item.maintenance &&
    !item.taskRunning &&
    item.archiveState !== 'archiving' &&
    item.archiveState !== 'ready'
  );
}

/**
 * 删除不能用的原因，能删时为空：这次维护期间要有完成的归档（维护期间租户只读，这份归档就是现在的完整数据），
 * 归档中、归档失败或还没归档时删除变灰，悬停看原因。
 */
export function deleteBlockedReason(item: MaintenanceItem): string {
  if (item.archiveState === 'ready' && !item.taskRunning) return '';
  if (item.archiveState === 'archiving') return $t('tenant.deletion.archivingHint');
  if (item.archiveState === 'failed') return $t('tenant.deletion.archiveFailedHint');
  if (item.taskRunning) return $t('tenant.deletion.taskRunningHint');
  return $t('tenant.deletion.needArchiveHint');
}
