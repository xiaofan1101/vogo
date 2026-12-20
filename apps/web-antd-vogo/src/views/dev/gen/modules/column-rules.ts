import type { GenApi } from '#/api/dev/gen';

import { $t } from '#/locales';

import {
  allowedControls,
  controls,
  controlTypes,
  defaultProps,
  inferControl,
  isManagedColumn,
  queryModeFor,
  storage,
} from './controls';

type Column = GenApi.MasterColumn;

export function isReferenceCandidate(col: Column) {
  return (
    storage(col).kind === 'bigint' &&
    !isManagedColumn(col.name) &&
    (col.name === 'pid' || col.name.endsWith('_id'))
  );
}

export function needsReference(col: Column) {
  return ['reference', 'tree'].includes(controls[col.formMode]?.source ?? '');
}

export function showReference(col: Column) {
  const source = controls[col.formMode]?.source;
  return needsReference(col) || (isReferenceCandidate(col) && !source);
}

export function referenceTableOptions(
  col: Column,
  table: string,
  tables: GenApi.SelectsData['refTables'],
  genType: number,
) {
  const tree = controls[col.formMode]?.source === 'tree';
  const options: GenApi.SelectOption[] = tables.filter((item) => !tree || item.isTree);
  if (table && (!tree || genType === 11) && !options.some((item) => item.value === table))
    options.unshift({ label: table, value: table });
  if (isReferenceCandidate(col))
    options.unshift({ label: $t('dev.texts.notAReference'), value: '-' });
  return options;
}

export function normalizeColumn(column: Column, genType: number, previous?: Column) {
  if (isManagedColumn(column.name)) column.isEdit = false;
  if (!allowedControls(column, genType).includes(column.formMode)) {
    column.formMode = inferControl(column, genType);
    column.dictType = column.formMode === 'Select' ? 'sys_common_status' : '';
    column.props = {};
  }
  const mode = column.formMode;
  const source = controls[mode]?.source;
  Object.assign(column, controlTypes(column, mode));
  if (source !== 'dict') column.dictType = '';
  if (source === 'attachment') column.refTable = 'sys_attachment';
  else if (!showReference(column) && source !== 'parent') column.refTable = '';
  if (source === 'json') column.isList = false;
  column.queryWhere = queryModeFor(mode, column.queryWhere);
  if (!column.queryWhere) column.isQuery = false;
  const { kind, scale } = storage(column);
  const before = previous ? storage(previous).kind : kind;
  const props = { ...column.props };
  // 表结构变化后保留通用属性，布尔开关和整数开关的取值不可通用。
  if (mode === 'Switch' && (kind === 'boolean') !== (before === 'boolean')) {
    delete props['checked-value'];
    delete props['unchecked-value'];
  }
  if (mode === 'InputNumber' && kind !== before) {
    for (const key of ['min', 'max']) {
      const value = props[key];
      if (value === undefined) continue;
      if (kind === 'bigint') props[key] = String(value);
      else if (
        before === 'bigint' &&
        Number(value) >= -2_147_483_648 &&
        Number(value) <= 2_147_483_647
      )
        props[key] = Number(value);
    }
  }
  column.props = { ...defaultProps(column, mode), ...props };
  if (mode === 'InputDecimal') column.props.precision = scale;
}

export function changeControl(column: Column, mode: string, genType: number, table: string) {
  if (mode === column.formMode || !allowedControls(column, genType).includes(mode)) return;
  const source = controls[mode]?.source;
  const old = controls[column.formMode]?.source;
  const retained = Object.entries(column.props).filter(
    ([key]) =>
      controls[mode]?.props.includes(key) && ['disabled', 'fixed', 'placeholder'].includes(key),
  );
  column.formMode = mode;
  column.props = Object.fromEntries(retained);
  if (source === 'parent') column.refTable = table;
  else if (needsReference(column)) {
    if (column.refTable === '-' || old === 'attachment') column.refTable = '';
  } else if (isReferenceCandidate(column)) column.refTable = '-';
  normalizeColumn(column, genType);
}

export function changeReference(col: Column, value: string, genType: number, table: string) {
  if (value === '-' && needsReference(col)) changeControl(col, 'InputNumber', genType, table);
  if (value && value !== '-' && col.formMode === 'InputNumber')
    changeControl(col, 'Reference', genType, table);
  col.refTable = value;
}

export function treeFields(columns: Column[], parent: boolean) {
  return columns
    .filter(
      (col) =>
        !isManagedColumn(col.name) &&
        (parent
          ? storage(col).kind === 'bigint' && ['parent_id', 'pid'].includes(col.name)
          : ['text', 'varchar'].includes(storage(col).kind)),
    )
    .map((col) => ({ value: col.name, label: `${col.name} (${col.dc || col.name})` }));
}

export function applyParent(columns: Column[], genType: number, pid: string, table: string) {
  for (const col of columns) {
    if (
      genType === 11 &&
      col.name === pid &&
      allowedControls(col, genType).includes('PidTreeSelect')
    ) {
      changeControl(col, 'PidTreeSelect', genType, table);
      col.refTable = table;
    } else if (col.formMode === 'PidTreeSelect') changeControl(col, 'Reference', genType, table);
  }
}

export function updateTree(
  columns: Column[],
  tree: GenApi.GenOptions['tree'],
  genType: number,
  table: string,
  pid?: string,
) {
  tree.pidColumn = genType === 11 ? (pid ?? treeFields(columns, true)[0]?.value ?? '') : '';
  tree.titleColumn =
    genType === 11 ? tree.titleColumn || treeFields(columns, false)[0]?.value || '' : '';
  applyParent(columns, genType, tree.pidColumn, table);
}

export function fitGrid(columns: Column[], cols: number) {
  for (const column of columns) column.formGridSpan = Math.min(column.formGridSpan, cols);
}

export function configurationError(
  columns: Column[],
  genType: number,
  options: GenApi.GenOptions,
  table: string,
  selects: GenApi.SelectsData,
) {
  const invalid = (name: string, field: string) => $t('dev.texts.controlInvalid', { name, field });
  if (genType === 11) {
    if (!treeFields(columns, true).some((item) => item.value === options.tree.pidColumn))
      return invalid(table, $t('dev.texts.parentId'));
    if (!treeFields(columns, false).some((item) => item.value === options.tree.titleColumn))
      return invalid(table, $t('dev.texts.treeTitleField'));
  }
  for (const col of columns) {
    const source = controls[col.formMode]?.source;
    const name = col.dc && col.dc !== col.name ? `${col.dc} (${col.name})` : col.name;
    if (!allowedControls(col, genType).includes(col.formMode))
      return invalid(name, $t('dev.texts.formComponent'));
    if (source === 'dict' && !col.dictType) return invalid(name, $t('dev.texts.bindDictionary'));
    if (
      needsReference(col) &&
      (!col.refTable ||
        col.refTable === '-' ||
        !referenceTableOptions(col, table, selects.refTables, genType).some(
          (opt) => opt.value === col.refTable,
        ))
    )
      return invalid(name, $t('dev.texts.referenceTable'));
    if ((source === 'parent') !== (genType === 11 && col.name === options.tree.pidColumn))
      return invalid(name, $t('dev.texts.parentId'));
    if (col.formMode === 'Switch' && storage(col).kind !== 'boolean') {
      const off = col.props['unchecked-value'];
      const on = col.props['checked-value'];
      if (!Number.isInteger(on)) return invalid(name, $t('dev.texts.onValue'));
      if (!Number.isInteger(off) || on === off) return invalid(name, $t('dev.texts.offValue'));
    }
    if (col.formGridSpan > options.presetStep.formGridCols)
      return invalid(name, $t('dev.texts.gridWidth'));
  }
  return '';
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
    'pidColumn',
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
      'props',
      'formGridSpan',
      'isList',
      'isExport',
      'isSort',
      'isQuery',
      'queryWhere',
      'align',
      'width',
    ]);
    normalizeColumn(column, fresh.genType, edited);
  }
}
