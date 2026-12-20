import type { GenApi } from '#/api/dev/gen';

import { $t } from '#/locales';

import { queryModeFor } from './query-modes';

// 与 generator.IsManagedColumn 一致，业务表单不能写主键、租户、审计和软删除字段。
const managed = new Set([
  'created_at',
  'created_by',
  'delete_batch_id',
  'deleted_at',
  'deleted_by',
  'id',
  'tenant_id',
  'updated_at',
  'updated_by',
]);

export function isManagedColumn(name: string) {
  return managed.has(name);
}

export function isReferenceCandidate(column: { goType: string; name: string }) {
  return (
    column.goType === 'int64' &&
    !isManagedColumn(column.name) &&
    (column.name === 'pid' || column.name.endsWith('_id'))
  );
}

// 「-」和后端 generator.RefTableNone 含义相同。留空时由后端推断。
export function referenceTableOptions(table: string, tables: GenApi.SelectOption[]) {
  const self =
    table && !tables.some((option) => option.value === table)
      ? [{ label: table, value: table }]
      : [];
  return [{ label: $t('dev.texts.notAReference'), value: '-' }, ...self, ...tables];
}

export function normalizeColumn(column: GenApi.MasterColumn) {
  if (isManagedColumn(column.name)) column.isEdit = false;
  if (!isReferenceCandidate(column)) column.refTable = '';
  column.queryWhere = queryModeFor(column.goType, column.sqlType, column.queryWhere ?? '');
  if (!column.queryWhere) column.isQuery = false;
}

// 仅把本次编辑的值叠加到同步结果，不覆盖重读到的表结构、新增列和其他人在服务器上修改的设置。
function applyChanges<T>(base: T, draft: T, result: T, keys: (keyof T)[]) {
  for (const key of keys) {
    if (JSON.stringify(base[key]) !== JSON.stringify(draft[key])) result[key] = draft[key];
  }
}

export function restoreDraft(
  base: GenApi.CodesDetail,
  draft: GenApi.CodesDetail,
  fresh: GenApi.CodesDetail,
  reset: boolean,
) {
  applyChanges(base, draft, fresh, ['genType', 'varName']);
  applyChanges(base.options, draft.options, fresh.options, ['autoOps']);
  applyChanges(base.options.menu, draft.options.menu, fresh.options.menu, ['name', 'icon', 'pid']);
  applyChanges(base.options.tree, draft.options.tree, fresh.options.tree, [
    'styleType',
    'titleColumn',
  ]);
  applyChanges(base.options.presetStep, draft.options.presetStep, fresh.options.presetStep, [
    'formGridCols',
  ]);
  if (reset) return;
  const before = new Map(base.masterColumns.map((col) => [col.name, col]));
  const edits = new Map(draft.masterColumns.map((col) => [col.name, col]));
  for (const column of fresh.masterColumns) {
    const saved = before.get(column.name);
    const edited = edits.get(column.name);
    if (!saved || !edited) continue;
    applyChanges(saved, edited, column, [
      'dc',
      'isEdit',
      'required',
      'unique',
      'formMode',
      'dictType',
      'refTable',
      'formRole',
      'formGridSpan',
      'isList',
      'isExport',
      'isSort',
      'isQuery',
      'queryWhere',
      'align',
      'width',
    ]);
    normalizeColumn(column);
  }
}
