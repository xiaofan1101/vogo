import type { GenApi } from '#/api/dev/gen';

import { $t } from '#/locales';

import { invalidProperty, propertyLabels } from './control-props';
import {
  allowedControls,
  allowsFormRole,
  controls,
  controlTypes,
  defaultProps,
  inferControl,
  isManagedColumn,
  queryModeFor,
  storage,
} from './controls';

type Column = GenApi.MasterColumn;

const reservedModules = new Set(
  'main break default func interface select case defer go map struct chan else goto package switch const fallthrough if range type continue for import return var'.split(
    ' ',
  ),
);
export function validModuleName(name: string) {
  return /^[a-z][a-z0-9]{0,31}$/.test(name) && !reservedModules.has(name);
}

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
  if (isReferenceCandidate(col) && !tree)
    options.unshift({ label: $t('dev.texts.notAReference'), value: '-' });
  return options;
}

export function setEditable(column: Column, editable: boolean) {
  column.isEdit = editable && !isManagedColumn(column.name);
  if (!allowsFormRole(column, column.formRole)) column.formRole = 'none';
}

function sharedProps(column: Column) {
  return Object.fromEntries(
    Object.entries(column.props ?? {}).filter(([key]) =>
      ['disabled', 'fixed', 'placeholder'].includes(key),
    ),
  );
}

export function normalizeColumn(column: Column, genType: number, previous?: Column) {
  if (!allowedControls(column, genType).includes(column.formMode)) {
    column.formMode = inferControl(column, genType);
    column.props = sharedProps(column);
    column.dictType = column.formMode === 'Select' ? 'sys_common_status' : '';
  }
  setEditable(column, column.isEdit);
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
  const props = Object.fromEntries(
    Object.entries(column.props ?? {}).filter(([key]) => controls[mode]?.props.includes(key)),
  );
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
  column.formMode = mode;
  column.props = sharedProps(column);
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
  function choice(selected: string, parent: boolean) {
    if (genType !== 11) return '';
    const choices = treeFields(columns, parent);
    if (!selected) return choices[0]?.value ?? '';
    return choices.some(({ value }) => value === selected) ? selected : '';
  }
  tree.pidColumn = choice(pid ?? tree.pidColumn, true);
  tree.titleColumn = choice(tree.titleColumn, false);
  applyParent(columns, genType, tree.pidColumn, table);
}

export function fitGrid(columns: Column[], cols: number) {
  for (const column of columns) column.formGridSpan = Math.min(column.formGridSpan || 1, cols);
}

export function configurationError(
  columns: Column[],
  genType: number,
  options: GenApi.GenOptions,
  table: string,
  selects: GenApi.SelectsData,
) {
  const invalid = (field: string, column?: Column) => {
    const name = column?.name ?? table;
    const label = column?.dc && column.dc !== name ? `${column.dc} (${name})` : name;
    return {
      column: column?.name,
      message: $t('dev.texts.controlInvalid', { name: label, field }),
    };
  };
  if (genType === 11) {
    if (!treeFields(columns, true).some((item) => item.value === options.tree.pidColumn))
      return invalid($t('dev.texts.parentId'));
    if (!treeFields(columns, false).some((item) => item.value === options.tree.titleColumn))
      return invalid($t('dev.texts.treeTitleField'));
  }
  for (const col of columns) {
    if (
      !col.isEdit &&
      !isManagedColumn(col.name) &&
      col.isAllowNull === 'NO' &&
      !(
        col.hasDefault ??
        (col.defaultValue !== null && col.defaultValue !== undefined && col.defaultValue !== '')
      )
    )
      return invalid($t('dev.texts.edit2'), col);
    const source = controls[col.formMode]?.source;
    if (!allowedControls(col, genType).includes(col.formMode))
      return invalid($t('dev.texts.formComponent'), col);
    if (!allowsFormRole(col, col.formRole)) return invalid($t('dev.texts.validationRule'), col);
    if (source === 'dict' && (!col.dictType || !/^[a-z][a-z0-9_]{0,63}$/.test(col.dictType)))
      return invalid($t('dev.texts.bindDictionary'), col);
    if (isReferenceCandidate(col) && !source && col.refTable !== '-')
      return invalid($t('dev.texts.referenceTable'), col);
    if (
      needsReference(col) &&
      (!col.refTable ||
        col.refTable === '-' ||
        !referenceTableOptions(col, table, selects.refTables, genType).some(
          (opt) => opt.value === col.refTable,
        ))
    )
      return invalid($t('dev.texts.referenceTable'), col);
    if ((source === 'parent') !== (genType === 11 && col.name === options.tree.pidColumn))
      return invalid($t('dev.texts.parentId'), col);
    const prop = invalidProperty(col);
    if (prop) return invalid(propertyLabels()[prop] ?? prop, col);
    if (col.formGridSpan < 1 || col.formGridSpan > options.presetStep.formGridCols)
      return invalid($t('dev.texts.gridWidth'), col);
  }
  return undefined;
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
  applyChanges(base, draft, fresh, ['genType', 'moduleName', 'businessName', 'tableComment']);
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
  // 仅覆盖本次拖动的顺序。新列没有旧位置，按同步结果的顺序追加。
  applyChanges(base.options, draft.options, fresh.options, ['visualFields']);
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
    const props = new Map(Object.entries(column.props));
    const keys = new Set([...Object.keys(saved.props), ...Object.keys(edited.props)]);
    for (const key of keys) {
      if (saved.props[key] === edited.props[key]) continue;
      const value = edited.props[key];
      if (value === undefined) props.delete(key);
      else props.set(key, value);
    }
    column.props = Object.fromEntries(props);
    normalizeColumn(column, fresh.genType, edited);
  }
}
