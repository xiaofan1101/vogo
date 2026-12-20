import type { GenApi } from '#/api/dev/gen';

import { computed } from 'vue';

import { $t } from '#/locales';

// 字段库只按名称对表中的真实列分组，类型与控件从表结构和已保存的列配置获得。
export type FieldPreset = { name: string; comment: string };
export interface VisualField extends GenApi.MasterColumn {
  sourceColumn?: GenApi.MasterColumn;
}

export const commonFields = computed<FieldPreset[]>(() => [
  { name: 'id', comment: $t('dev.texts.primaryKey') },
  { name: 'name', comment: $t('dev.texts.name') },
  { name: 'title', comment: $t('dev.texts.title') },
  { name: 'status', comment: $t('dev.texts.status') },
  { name: 'sort', comment: $t('dev.texts.sortOrder') },
  { name: 'remark', comment: $t('dev.texts.remarks') },
]);

export const baseFields = computed<FieldPreset[]>(() => [
  { name: 'tenant_id', comment: $t('dev.texts.tenantId') },
  { name: 'parent_id', comment: $t('dev.texts.parentId') },
  { name: 'description', comment: $t('dev.texts.description') },
  { name: 'cover', comment: $t('dev.texts.coverImage') },
  { name: 'content', comment: $t('dev.texts.content') },
  { name: 'price', comment: $t('dev.texts.price') },
]);

export const seniorFields = computed<FieldPreset[]>(() => [
  { name: 'created_at', comment: $t('dev.texts.createdAt') },
  { name: 'updated_at', comment: $t('dev.texts.updatedAt') },
  { name: 'deleted_at', comment: $t('dev.texts.deletedAt') },
  { name: 'created_by', comment: $t('dev.texts.createdBy') },
  { name: 'updated_by', comment: $t('dev.texts.updatedBy') },
  { name: 'deleted_by', comment: $t('dev.texts.deletedBy') },
]);

export function snakeToPascal(value: string): string {
  return value
    .split('_')
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join('');
}

export function snakeToCamel(value: string): string {
  const pascal = snakeToPascal(value);
  return pascal.charAt(0).toLowerCase() + pascal.slice(1);
}
