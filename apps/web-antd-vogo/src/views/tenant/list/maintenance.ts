import type { TenantApi } from '#/api/tenant/tenant';

import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';
import { joinList, labelValue, withNote } from '#/utils/list-text';

/** 租户在恢复数据（维护中）时列表状态列里的标签文字：「维护中（原因）」；不在维护中时为空。 */
export function maintenanceLabel(item: Pick<TenantApi.Item, 'maintenanceReason'>): string {
  if (!item.maintenanceReason) return '';
  return withNote(
    $t('tenant.maintenance.tag'),
    $t(`tenant.maintenance.reasons.${item.maintenanceReason}`),
  );
}

/** 悬停标签时的详情：对应的任务编号、开始时间和发起人。 */
export function maintenanceDetail(
  item: Pick<
    TenantApi.Item,
    'maintenanceReason' | 'maintenanceStartedAt' | 'maintenanceStartedByName' | 'maintenanceTaskId'
  >,
): string {
  if (!item.maintenanceReason) return '';
  return joinList([
    labelValue($t('tenant.maintenance.taskId'), item.maintenanceTaskId),
    labelValue($t('tenant.maintenance.startedAt'), formatDateTime(item.maintenanceStartedAt)),
    labelValue($t('tenant.maintenance.startedBy'), item.maintenanceStartedByName || '—'),
  ]);
}
