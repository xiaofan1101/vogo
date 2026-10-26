import type { StorageConfigApi } from '#/api/system/storage-config';

/** 默认配置仍接收新上传，不能迁出；没有文件的配置无需迁移。与后端校验一致。 */
export function canMigrateFrom(item: StorageConfigApi.Item, fileCount: number) {
  return !item.isDefault && fileCount > 0;
}

/** 迁移目标：除源配置外的启用配置。 */
export function migrationTargets(items: StorageConfigApi.Item[], sourceId: string) {
  return items.filter((item) => item.id !== sourceId && item.status === 1);
}

/** 已处理（复制成功或失败）的文件占比。 */
export function migrationPercent(
  item: Pick<StorageConfigApi.Migration, 'failedCount' | 'migratedCount' | 'totalCount'>,
) {
  if (item.totalCount <= 0) return 100;
  return Math.min(
    100,
    Math.round(((item.migratedCount + item.failedCount) / item.totalCount) * 100),
  );
}
